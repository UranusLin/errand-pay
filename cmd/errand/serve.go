package main

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/crypto"
	"golang.org/x/sync/errgroup"

	"github.com/UranusLin/errand-pay/agent/wire"
	"github.com/UranusLin/errand-pay/api"
	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/indexer"
	"github.com/UranusLin/errand-pay/core/relayer"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/core/vaultops"
)

const shutdownGrace = 10 * time.Second

// instanceLockKey is the advisory-lock key serve holds. It is always
// store.InstanceLockKey in production; tests replace it so they never take
// the production key on a shared database.
var instanceLockKey = store.InstanceLockKey

// relayerKey parses ERRAND_RELAYER_PK. The returned error never contains any
// part of the value (parser errors can echo characters of it).
func relayerKey(raw string) (*ecdsa.PrivateKey, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, errors.New("ERRAND_RELAYER_PK is required")
	}
	key, err := crypto.HexToECDSA(strings.TrimPrefix(strings.TrimPrefix(raw, "0x"), "0X"))
	if err != nil {
		return nil, errors.New("ERRAND_RELAYER_PK is not a valid private key (expected 64 hex characters)")
	}
	return key, nil
}

// serve runs the relayer, indexer and HTTP API until SIGINT/SIGTERM.
func serve(stderr io.Writer) int {
	fail := func(err error) int {
		_, _ = fmt.Fprintf(stderr, "errand serve: %v\n", err)
		return 1
	}
	cfg, err := config.Load()
	if err != nil {
		return fail(err)
	}
	key, err := relayerKey(cfg.RelayerKey)
	if err != nil {
		return fail(err)
	}
	log := slog.New(slog.NewTextHandler(stderr, nil))

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// One serve per database: the relayer owns the nonce sequence, and limits
	// and SSE fan-out are in memory. Held on a dedicated connection until exit.
	lock, err := store.AcquireInstanceLock(sigCtx, cfg.DatabaseURL, instanceLockKey)
	if errors.Is(err, store.ErrInstanceLocked) {
		return fail(errors.New("another errand serve instance is using this database"))
	}
	if err != nil {
		return fail(err)
	}
	defer lock.Release()

	c, err := chain.Dial(sigCtx, cfg)
	if err != nil {
		return fail(err)
	}
	defer c.Eth.Close()
	st, err := store.Open(sigCtx, cfg.DatabaseURL)
	if err != nil {
		return fail(err)
	}
	defer st.Close()
	if err := store.Migrate(sigCtx, st.Pool()); err != nil {
		return fail(err)
	}

	rl := relayer.New(c, st, key, relayer.Options{MaxGas: cfg.MaxGas, Logger: log})
	ix := indexer.New(c, st, indexer.Options{
		Confirmations: cfg.Confirmations, PollInterval: cfg.PollInterval, BatchSize: cfg.IndexerBatch, Logger: log,
	})
	deps := api.Deps{
		Config: cfg, RelayerAddress: rl.Address(), Vaults: vaultops.New(c, rl), Store: st,
		Chain: api.ChainReader{C: c}, Events: ix, Logger: log, DisputeWindow: c.Dep.DisputeWindow,
	}
	var ag *wire.Runtime
	if on, missing := agentGate(cfg, log); on {
		if ag, err = wire.Build(sigCtx, wire.Deps{Config: cfg, Log: log, Chain: c, Store: st, Relayer: rl, Indexer: ix}); err != nil {
			return fail(err)
		}
		deps.Agent = ag.API // only ever a non-nil value: a nil *T inside the interface would not read as disabled
	} else {
		deps.AgentMissing = missing
	}
	handler, err := api.New(deps)
	if err != nil {
		return fail(err)
	}

	// Bind the nonce state to this key before the API can queue anything, so a
	// key change is judged only on rows left by the previous process.
	if err := rl.Bind(sigCtx); err != nil {
		return fail(err)
	}

	g, gctx := errgroup.WithContext(sigCtx)
	srv := api.NewServer(gctx, cfg.HTTPAddr, handler)
	g.Go(func() error { return rl.Run(gctx) })
	g.Go(func() error { return ix.Run(gctx) })
	if ag != nil {
		// Pick up runs left over from the previous process; Watch's own resync
		// retries if this fails. A Watch failure other than the shutdown context
		// stops the process like the other components.
		if err := ag.Service.Resume(gctx); err != nil {
			log.Error("agent resume failed; Watch will retry", "err", err)
		}
		g.Go(func() error {
			if err := ag.Service.Watch(gctx); err != nil && !errors.Is(err, context.Canceled) {
				return fmt.Errorf("agent watch: %w", err)
			}
			return nil
		})
	}
	g.Go(func() error {
		log.Info("http listening", "addr", cfg.HTTPAddr, "relayer", rl.Address().Hex())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return fmt.Errorf("http server: %w", err)
		}
		return nil
	})
	g.Go(func() error {
		<-gctx.Done()
		ctx, cancel := context.WithTimeout(context.Background(), shutdownGrace)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			_ = srv.Close()
		}
		if ag != nil {
			_ = ag.Service.Shutdown(ctx)
		}
		return nil
	})
	if err := g.Wait(); err != nil {
		return fail(err)
	}
	log.Info("shut down cleanly")
	return 0
}
