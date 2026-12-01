package store

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Relay transaction statuses.
const (
	StatusQueued  = "queued"
	StatusSent    = "sent"
	StatusMined   = "mined"
	StatusFailed  = "failed"
	StatusDropped = "dropped"
)

// ErrNotQueued is returned by SignAndMarkSent when the row is no longer queued.
var ErrNotQueued = errors.New("store: relay tx is not queued")

// ErrNotFound is returned (wrapped) when a relay tx does not exist.
var ErrNotFound = errors.New("store: relay tx not found")

// ErrIdempotencyConflict is returned by InsertRelayTx when the idempotency key
// exists with a different payload (kind, vault, to, data).
var ErrIdempotencyConflict = errors.New("store: idempotency key reused with a different payload")

// RelayTx is one row of relay_txs.
type RelayTx struct {
	ID             uuid.UUID
	Kind           string
	Vault, To      common.Address
	Data           []byte
	Nonce          *uint64
	TxHash         *common.Hash
	Status         string
	ErrorName      string
	ErrorDetail    string
	GasUsed        *uint64
	BlockNumber    *uint64
	IdempotencyKey string // "" is stored as NULL
	RawTx          []byte
	Hashes         []common.Hash // every hash broadcast for Nonce, oldest first
	Resends        int
	CancelStart    *int // index into Hashes of the first cancel tx; nil when not cancelling
	PayloadHash    common.Hash
	SentAt         *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// ComputePayloadHash hashes the caller-controlled fields with length prefixes.
func (t RelayTx) ComputePayloadHash() common.Hash {
	h := sha256.New()
	for _, f := range [][]byte{[]byte(t.Kind), t.Vault.Bytes(), t.To.Bytes(), t.Data} {
		var n [8]byte
		binary.BigEndian.PutUint64(n[:], uint64(len(f)))
		h.Write(n[:])
		h.Write(f)
	}
	return common.BytesToHash(h.Sum(nil))
}

// SignedTx is what a signing callback hands back to SignAndMarkSent.
type SignedTx struct {
	Hash common.Hash
	Raw  []byte
}

const relayCols = `id, kind, vault, to_addr, data, nonce, tx_hash, status, error_name, error_detail,
	gas_used, block_number, coalesce(idempotency_key, ''), payload_hash, raw_tx, hashes, resends, cancel_start, sent_at, created_at, updated_at`

func scanRelayTx(row pgx.Row) (RelayTx, error) {
	var (
		t                        RelayTx
		vault, to, hash, payload []byte
		hashes                   [][]byte
		nonce, gasUsed, blockNo  *int64
	)
	err := row.Scan(&t.ID, &t.Kind, &vault, &to, &t.Data, &nonce, &hash, &t.Status, &t.ErrorName, &t.ErrorDetail,
		&gasUsed, &blockNo, &t.IdempotencyKey, &payload, &t.RawTx, &hashes, &t.Resends, &t.CancelStart, &t.SentAt, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		return RelayTx{}, err
	}
	t.PayloadHash = common.BytesToHash(payload)
	t.Vault, t.To = common.BytesToAddress(vault), common.BytesToAddress(to)
	if hash != nil {
		h := common.BytesToHash(hash)
		t.TxHash = &h
	}
	for _, h := range hashes {
		t.Hashes = append(t.Hashes, common.BytesToHash(h))
	}
	t.Nonce, t.GasUsed, t.BlockNumber = u64(nonce), u64(gasUsed), u64(blockNo)
	return t, nil
}

func u64(v *int64) *uint64 {
	if v == nil {
		return nil
	}
	x := uint64(*v)
	return &x
}

func nullKey(k string) *string {
	if k == "" {
		return nil
	}
	return &k
}

// InsertRelayTx inserts t (status queued or failed; ID is generated when zero).
// When t.IdempotencyKey is already present, the existing row is returned and
// nothing is written (ErrIdempotencyConflict if its payload differs). When a
// queued t has the payload of a row that is still queued or sent, that row is
// returned instead, whatever its key: the partial unique index
// relay_txs_inflight_payload_idx makes this race-free across processes.
func (s *Store) InsertRelayTx(ctx context.Context, t RelayTx) (RelayTx, error) {
	if t.ID == uuid.Nil {
		t.ID = uuid.New()
	}
	payload := t.ComputePayloadHash()
	// The conflicting row may turn terminal between the INSERT and the lookup;
	// then the INSERT is simply retried.
	for range 5 {
		row := s.pool.QueryRow(ctx, `
			INSERT INTO relay_txs (id, kind, vault, to_addr, data, status, error_name, error_detail, idempotency_key, payload_hash)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
			ON CONFLICT DO NOTHING
			RETURNING `+relayCols,
			t.ID, t.Kind, t.Vault.Bytes(), t.To.Bytes(), t.Data, t.Status, t.ErrorName, t.ErrorDetail, nullKey(t.IdempotencyKey), payload.Bytes())
		got, err := scanRelayTx(row)
		if !errors.Is(err, pgx.ErrNoRows) {
			return got, err
		}
		if t.IdempotencyKey != "" {
			existing, err := s.RelayTxByKey(ctx, t.IdempotencyKey)
			if err == nil {
				if existing.PayloadHash != payload {
					return RelayTx{}, ErrIdempotencyConflict
				}
				return existing, nil
			}
			if !errors.Is(err, ErrNotFound) {
				return RelayTx{}, err
			}
		}
		existing, err := s.InFlightByPayload(ctx, payload)
		if err == nil {
			return existing, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return RelayTx{}, err
		}
	}
	return RelayTx{}, errors.New("store: insert relay tx: conflict did not resolve")
}

// InFlightByPayload returns the queued or sent row with this payload hash
// (ErrNotFound when there is none).
func (s *Store) InFlightByPayload(ctx context.Context, payload common.Hash) (RelayTx, error) {
	t, err := scanRelayTx(s.pool.QueryRow(ctx, `SELECT `+relayCols+` FROM relay_txs
		WHERE payload_hash = $1 AND status IN ('queued', 'sent')`, payload.Bytes()))
	return t, notFound(err)
}

// GetRelayTx loads a row by id.
func (s *Store) GetRelayTx(ctx context.Context, id uuid.UUID) (RelayTx, error) {
	t, err := scanRelayTx(s.pool.QueryRow(ctx, `SELECT `+relayCols+` FROM relay_txs WHERE id = $1`, id))
	return t, notFound(err)
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w", ErrNotFound)
	}
	return err
}

// RelayTxByKey loads a row by idempotency key (ErrNotFound when absent).
func (s *Store) RelayTxByKey(ctx context.Context, key string) (RelayTx, error) {
	t, err := scanRelayTx(s.pool.QueryRow(ctx, `SELECT `+relayCols+` FROM relay_txs WHERE idempotency_key = $1`, key))
	return t, notFound(err)
}

func (s *Store) queryRelayTxs(ctx context.Context, sql string, args ...any) ([]RelayTx, error) {
	rows, err := s.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RelayTx
	for rows.Next() {
		t, err := scanRelayTx(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// NextQueued returns the oldest queued row, or nil when there is none.
func (s *Store) NextQueued(ctx context.Context) (*RelayTx, error) {
	rows, err := s.queryRelayTxs(ctx, `SELECT `+relayCols+` FROM relay_txs
		WHERE status = 'queued' ORDER BY created_at, id LIMIT 1`)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

// ListSent returns all rows in status sent, ordered by nonce.
func (s *Store) ListSent(ctx context.Context) ([]RelayTx, error) {
	return s.queryRelayTxs(ctx, `SELECT `+relayCols+` FROM relay_txs WHERE status = 'sent' ORDER BY nonce`)
}

// FailQueued marks a queued row failed without ever assigning a nonce.
func (s *Store) FailQueued(ctx context.Context, id uuid.UUID, name, detail string) error {
	_, err := s.pool.Exec(ctx, `UPDATE relay_txs SET status = 'failed', error_name = $2, error_detail = $3, updated_at = now()
		WHERE id = $1 AND status = 'queued'`, id, name, detail)
	return err
}

// SignAndMarkSent assigns the next nonce to the queued row id and moves it to
// sent, atomically, recording relayer_state.address as the row's sender. The
// single relayer_state row is locked FOR UPDATE for the
// duration, so concurrent callers (and restarts) can never hand out a nonce
// twice. sign is called inside the transaction with the assigned nonce; if it
// fails nothing is changed and no nonce is consumed. The caller must broadcast
// the returned raw transaction afterwards; the hash and raw bytes are already
// durable, so a crash before broadcasting is recoverable.
func (s *Store) SignAndMarkSent(ctx context.Context, id uuid.UUID, now time.Time, sign func(nonce uint64) (SignedTx, error)) (RelayTx, uint64, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RelayTx{}, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		next   int64
		sender []byte
	)
	if err := tx.QueryRow(ctx, `SELECT next_nonce, address FROM relayer_state WHERE id = 1 FOR UPDATE`).Scan(&next, &sender); err != nil {
		return RelayTx{}, 0, fmt.Errorf("lock relayer_state: %w", err)
	}
	var status string
	if err := tx.QueryRow(ctx, `SELECT status FROM relay_txs WHERE id = $1 FOR UPDATE`, id).Scan(&status); err != nil {
		return RelayTx{}, 0, err
	}
	if status != StatusQueued {
		return RelayTx{}, 0, ErrNotQueued
	}
	nonce := uint64(next)
	signed, err := sign(nonce)
	if err != nil {
		return RelayTx{}, 0, err
	}
	row := tx.QueryRow(ctx, `UPDATE relay_txs SET nonce = $2, tx_hash = $3, raw_tx = $4, hashes = ARRAY[$3::bytea],
			status = 'sent', sent_at = $5, sender = $6, updated_at = now()
		WHERE id = $1 RETURNING `+relayCols, id, next, signed.Hash.Bytes(), signed.Raw, now, sender)
	out, err := scanRelayTx(row)
	if err != nil {
		return RelayTx{}, 0, err
	}
	if _, err := tx.Exec(ctx, `UPDATE relayer_state SET next_nonce = $1 WHERE id = 1`, next+1); err != nil {
		return RelayTx{}, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RelayTx{}, 0, err
	}
	return out, nonce, nil
}

// ReplaceSent records a replacement transaction (same nonce, higher fees).
func (s *Store) ReplaceSent(ctx context.Context, id uuid.UUID, signed SignedTx, resends int, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE relay_txs SET tx_hash = $2, raw_tx = $3, hashes = hashes || $2::bytea,
			resends = $4, sent_at = $5, error_detail = '', updated_at = now()
		WHERE id = $1 AND status = 'sent'`, id, signed.Hash.Bytes(), signed.Raw, resends, now)
	return err
}

// StartCancel records the first cancel transaction (same nonce) for a sent row.
func (s *Store) StartCancel(ctx context.Context, id uuid.UUID, signed SignedTx, now time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE relay_txs SET tx_hash = $2, raw_tx = $3, cancel_start = cardinality(hashes),
			hashes = hashes || $2::bytea, sent_at = $4, error_detail = '', updated_at = now()
		WHERE id = $1 AND status = 'sent' AND cancel_start IS NULL`, id, signed.Hash.Bytes(), signed.Raw, now)
	return err
}

// TouchSent restarts the receipt timer of a sent row and replaces its detail.
func (s *Store) TouchSent(ctx context.Context, id uuid.UUID, now time.Time, detail string) error {
	_, err := s.pool.Exec(ctx, `UPDATE relay_txs SET sent_at = $2, error_detail = $3, updated_at = now()
		WHERE id = $1 AND status = 'sent'`, id, now, detail)
	return err
}

// MarkDropped records that a cancel transaction consumed the nonce: the
// original action did not execute.
func (s *Store) MarkDropped(ctx context.Context, id uuid.UUID, cancelHash common.Hash, gasUsed, block uint64) error {
	_, err := s.pool.Exec(ctx, `UPDATE relay_txs SET status = 'dropped', tx_hash = $2, gas_used = $3, block_number = $4,
			error_name = '', error_detail = 'not executed: cancelled after no receipt', updated_at = now()
		WHERE id = $1 AND status = 'sent'`, id, cancelHash.Bytes(), int64(gasUsed), int64(block))
	return err
}

// SetDetail stores a non-terminal diagnostic (e.g. the last broadcast error).
func (s *Store) SetDetail(ctx context.Context, id uuid.UUID, detail string) error {
	_, err := s.pool.Exec(ctx, `UPDATE relay_txs SET error_detail = $2, updated_at = now() WHERE id = $1 AND status = 'sent'`, id, detail)
	return err
}

// MarkMined records a successful receipt for hash.
func (s *Store) MarkMined(ctx context.Context, id uuid.UUID, hash common.Hash, gasUsed, block uint64) error {
	_, err := s.pool.Exec(ctx, `UPDATE relay_txs SET status = 'mined', tx_hash = $2, gas_used = $3, block_number = $4,
			error_name = '', error_detail = '', updated_at = now()
		WHERE id = $1 AND status = 'sent'`, id, hash.Bytes(), int64(gasUsed), int64(block))
	return err
}

// MarkFailedMined records a reverted receipt (status 0) for hash.
func (s *Store) MarkFailedMined(ctx context.Context, id uuid.UUID, hash common.Hash, gasUsed, block uint64, name, detail string) error {
	_, err := s.pool.Exec(ctx, `UPDATE relay_txs SET status = 'failed', tx_hash = $2, gas_used = $3, block_number = $4,
			error_name = $5, error_detail = $6, updated_at = now()
		WHERE id = $1 AND status = 'sent'`, id, hash.Bytes(), int64(gasUsed), int64(block), name, detail)
	return err
}

// MarkTerminal moves a sent row to failed with a reason (dropped is reserved
// for MarkDropped: a row may only be dropped once a cancel tx consumed its nonce).
func (s *Store) MarkTerminal(ctx context.Context, id uuid.UUID, status, name, detail string) error {
	if status != StatusFailed {
		return fmt.Errorf("store: invalid terminal status %q", status)
	}
	_, err := s.pool.Exec(ctx, `UPDATE relay_txs SET status = $2, error_name = $3, error_detail = $4, updated_at = now()
		WHERE id = $1 AND status = 'sent'`, id, status, name, detail)
	return err
}

// ErrRelayerKeyChanged is returned (wrapped) by BindRelayer when the relayer
// account differs from the stored one while transactions are outstanding.
var ErrRelayerKeyChanged = errors.New("store: relayer key changed")

// RelayerBinding is the outcome of BindRelayer.
type RelayerBinding struct {
	NextNonce uint64
	// Previous is the account stored before this call (nil on first start).
	// When it differs from the bound address, next_nonce was reset.
	Previous *common.Address
}

// BindRelayer ties relayer_state to addr, the account about to send, given
// that account's pending nonce on the node. Under the relayer_state row lock:
//   - no stored account: store addr, next_nonce = max(next_nonce, pending);
//   - same account: next_nonce = max(next_nonce, pending);
//   - another account: refuse (ErrRelayerKeyChanged) while any row is queued or
//     sent, since those belong to the old account's nonce sequence; otherwise
//     store addr and reset next_nonce to pending.
func (s *Store) BindRelayer(ctx context.Context, addr common.Address, pending uint64) (RelayerBinding, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return RelayerBinding{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var (
		next   int64
		stored []byte
	)
	if err := tx.QueryRow(ctx, `SELECT next_nonce, address FROM relayer_state WHERE id = 1 FOR UPDATE`).Scan(&next, &stored); err != nil {
		return RelayerBinding{}, fmt.Errorf("lock relayer_state: %w", err)
	}
	var out RelayerBinding
	newNext := max(next, int64(pending))
	if stored != nil {
		prev := common.BytesToAddress(stored)
		out.Previous = &prev
		if prev != addr {
			var outstanding int
			if err := tx.QueryRow(ctx, `SELECT count(*) FROM relay_txs WHERE status IN ('queued', 'sent')`).Scan(&outstanding); err != nil {
				return RelayerBinding{}, err
			}
			if outstanding > 0 {
				return RelayerBinding{}, fmt.Errorf("%w from %s to %s while %d transactions are outstanding (queued or sent); "+
					"restart with the previous ERRAND_RELAYER_PK until they are mined, failed or dropped", ErrRelayerKeyChanged,
					prev.Hex(), addr.Hex(), outstanding)
			}
			newNext = int64(pending)
		}
	}
	if _, err := tx.Exec(ctx, `UPDATE relayer_state SET next_nonce = $1, address = $2 WHERE id = 1`, newNext, addr.Bytes()); err != nil {
		return RelayerBinding{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return RelayerBinding{}, err
	}
	out.NextNonce = uint64(newNext)
	return out, nil
}

// RaiseNextNonce sets next_nonce = max(current, n) and returns the result.
func (s *Store) RaiseNextNonce(ctx context.Context, n uint64) (uint64, error) {
	var out int64
	err := s.pool.QueryRow(ctx, `UPDATE relayer_state SET next_nonce = GREATEST(next_nonce, $1) WHERE id = 1 RETURNING next_nonce`,
		int64(n)).Scan(&out)
	return uint64(out), err
}

// NextNonce returns relayer_state.next_nonce.
func (s *Store) NextNonce(ctx context.Context) (uint64, error) {
	var out int64
	err := s.pool.QueryRow(ctx, `SELECT next_nonce FROM relayer_state WHERE id = 1`).Scan(&out)
	return uint64(out), err
}
