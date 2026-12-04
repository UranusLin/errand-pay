// Package aevumair is the Aevum Air flight merchant: it quotes Duffel (test
// mode) flights as merchant-signed carts, watches the Escrow for paid carts,
// books the flight, marks the escrow order fulfilled and releases the funds
// after the dispute window. A booking failure cancels the escrow order so the
// buyer is refunded. One binary serves several fictional brands (Aevum Air,
// ShadyFly) that share one database; every row is keyed by merchant address.
//
// One process per merchant key: `aevumair serve` holds a per-merchant
// Postgres advisory lock (InstanceLockKey, never errand serve's key). The
// double-booking guard does not rely on it: every write that re-opens
// CreateOrder compares create_calls to the value read.
//
// A hold booking (instant payment unavailable) is marked fulfilled on chain
// while still unpaid at Duffel: a real deployment needs an operator to pay
// it before payment_required_by; in the sandbox demo that is informational.
package aevumair

import (
	"context"
	"crypto/ecdsa"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

// Deps wires a Service.
type Deps struct {
	Config Config
	DB     *pgxpool.Pool
	Duffel duffel.Client
	Chain  Chain
	Now    func() time.Time // wall clock (backoff, give-up, quote bookkeeping); default time.Now
	Logger *slog.Logger
}

// Service is one merchant instance.
type Service struct {
	cfg      Config
	key      *ecdsa.PrivateKey
	merchant common.Address
	store    *db
	duffel   duffel.Client
	chain    Chain
	now      func() time.Time
	log      *slog.Logger
	ipLim    *limiter
	trusted  []netip.Prefix // exempt from ipLim (socket peer address)

	headMu  sync.Mutex
	head    Head
	headAt  time.Time
	headSet bool

	// failpoint, when set (tests only), is called at every "persisted, about
	// to act" and "acted, about to persist" point; an error aborts the pass
	// as if the process had died there.
	failpoint func(name string) error
}

// Failpoints, in the order a successful order passes them.
const (
	fpBookingCommitted = "booking-committed" // funded -> booking committed, nothing sent to Duffel
	fpCreateAuthorised = "create-authorised" // create guard consumed, CreateOrder not called yet
	fpHoldChosen       = "hold-chosen"       // instant rejected (payment unavailable), hold mode stored
	fpOrderCreated     = "order-created"     // CreateOrder succeeded, not stored
	fpBookedCommitted  = "booked-committed"  // booked stored, markFulfilled not sent
	fpFulfilSent       = "fulfil-sent"       // markFulfilled mined, not stored
	fpCancelSent       = "cancel-sent"       // cancel mined, not stored
	fpReleaseSent      = "release-sent"      // release mined, not stored
)

// New validates the dependencies and returns a Service.
func New(d Deps) (*Service, error) {
	switch {
	case d.Config.MerchantKey == nil:
		return nil, errors.New("aevumair: merchant key required")
	case d.DB == nil:
		return nil, errors.New("aevumair: database required")
	case d.Duffel == nil:
		return nil, errors.New("aevumair: duffel client required")
	case d.Chain == nil:
		return nil, errors.New("aevumair: chain required")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logger == nil {
		d.Logger = slog.New(slog.DiscardHandler)
	}
	merchant := crypto.PubkeyToAddress(d.Config.MerchantKey.PublicKey)
	perMin, burst := d.Config.RatePerMin, d.Config.RateBurst
	if perMin == 0 {
		perMin = ipRequestsPerMinute
	}
	if burst == 0 {
		burst = perMin
	}
	s := &Service{
		cfg: d.Config, key: d.Config.MerchantKey, merchant: merchant, duffel: d.Duffel, chain: d.Chain, now: d.Now,
		log:     d.Config.RedactLogger(d.Logger).With("merchant", d.Config.Name),
		store:   &db{pool: d.DB, merchant: merchant.Bytes(), now: d.Now},
		ipLim:   newLimiter(int(perMin), int(burst), d.Now),
		trusted: d.Config.TrustedClients,
	}
	s.cfg.Merchant = merchant
	return s, nil
}

// Merchant is this instance's on-chain address.
func (s *Service) Merchant() common.Address { return s.merchant }

func (s *Service) logStartup() {
	s.log.Info("aevumair starting", "config", s.cfg)
}

// abortError marks a failpoint abort: the pass stops at once.
type abortError struct{ err error }

func (e *abortError) Error() string { return "aborted at failpoint: " + e.err.Error() }
func (e *abortError) Unwrap() error { return e.err }

func (s *Service) fp(name string) error {
	if s.failpoint == nil {
		return nil
	}
	if err := s.failpoint(name); err != nil {
		return &abortError{err}
	}
	return nil
}

// cachedHead returns the chain head, cached for a few seconds. Quotes use the
// chain's time (not the wall clock) because the contracts compare against it.
func (s *Service) cachedHead(ctx context.Context) (Head, error) {
	s.headMu.Lock()
	defer s.headMu.Unlock()
	now := s.now()
	if s.headSet && now.Sub(s.headAt) < 3*time.Second && !now.Before(s.headAt) {
		return s.head, nil
	}
	h, err := s.chain.Head(ctx)
	if err != nil {
		return Head{}, err
	}
	s.head, s.headAt, s.headSet = h, now, true
	return h, nil
}

// RunFulfil polls logs and advances orders until ctx ends.
func (s *Service) RunFulfil(ctx context.Context) error {
	return s.loop(ctx, "fulfil", s.cfg.PollInterval, s.FulfilOnce)
}

// RunRelease releases fulfilled orders after the dispute window until ctx ends.
func (s *Service) RunRelease(ctx context.Context) error {
	return s.loop(ctx, "release", 5*s.cfg.PollInterval, s.ReleaseOnce)
}

func (s *Service) loop(ctx context.Context, name string, every time.Duration, once func(context.Context) error) error {
	if every <= 0 {
		every = 2 * time.Second
	}
	s.log.Info("worker started", "worker", name, "every", every)
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if err := once(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn(name+" pass", "err", err)
		}
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// backoff for retryable work: 5s, 10s, 20s ... capped at 2 minutes.
func backoff(attempts int) time.Duration {
	d := 5 * time.Second
	for i := 0; i < attempts && d < 2*time.Minute; i++ {
		d *= 2
	}
	return min(d, 2*time.Minute)
}

// migrateLockKey serialises migrations between merchant instances starting
// together (goose takes no lock of its own). It is not errand serve's key.
const migrateLockKey int64 = 0x61_69_72_6d_69_67 // "airmig"

// Migrate applies the shared embedded migrations under an advisory lock.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, migrateLockKey); err != nil {
		return fmt.Errorf("migrate lock: %w", err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, migrateLockKey) }()
	return store.Migrate(ctx, pool)
}

// InstanceLockKey is the per-merchant advisory-lock key: one process per
// merchant key (two would race on bookings), any number of merchants per
// database. It never equals store.InstanceLockKey in practice.
func InstanceLockKey(merchant common.Address) int64 {
	h := crypto.Keccak256([]byte("aevumair-instance"), merchant[:])
	return int64(binary.BigEndian.Uint64(h[:8]) & 0x7fff_ffff_ffff_ffff)
}
