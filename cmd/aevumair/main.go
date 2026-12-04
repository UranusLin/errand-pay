// Command aevumair runs a fictional flight merchant (Aevum Air, or ShadyFly
// with AIR_NAME=ShadyFly) against the Duffel sandbox and the Errand Escrow.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/UranusLin/errand-pay/core/chain"
	"github.com/UranusLin/errand-pay/core/config"
	"github.com/UranusLin/errand-pay/core/store"
	"github.com/UranusLin/errand-pay/merchants/aevumair"
	"github.com/UranusLin/errand-pay/merchants/duffel"
)

const (
	usage = `usage: aevumair <command>

commands:
  serve     run the merchant HTTP API and the fulfilment and release workers
`
	shutdownGrace = 10 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "serve":
		return serve(stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "aevumair: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// serve runs until SIGINT/SIGTERM. The merchant key and the Duffel token are
// never printed: config errors are written without values.
func serve(stderr io.Writer) int {
	redact := func(s string) string { return s } // config errors never contain values
	fail := func(err error) int {
		_, _ = fmt.Fprint(stderr, redact(fmt.Sprintf("aevumair serve: %v\n", err)))
		return 1
	}
	cfg, err := aevumair.LoadConfig()
	if err != nil {
		return fail(err)
	}
	redact = cfg.Redact // e.g. a database error echoing the DSN
	log := cfg.RedactLogger(slog.New(slog.NewTextHandler(stderr, nil))).With("merchant", cfg.Name)

	var dc duffel.Client
	if cfg.FakeDuffel {
		log.Warn("FAKE DUFFEL: AIR_FAKE_DUFFEL=1, using the built-in fake catalogue (TPE->NRT, JFK->EWR, next 366 days); nothing is booked anywhere")
		dc = aevumair.NewFakeCatalogue(time.Now())
	} else if dc, err = duffel.New(cfg.DuffelToken, "", nil); err != nil {
		return fail(errors.New("duffel client: test-mode token required"))
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// One process per merchant key (two would race on bookings); several
	// merchants may share the database. Not errand serve's lock.
	lock, err := store.AcquireInstanceLock(sigCtx, cfg.DatabaseURL, aevumair.InstanceLockKey(cfg.Merchant))
	if errors.Is(err, store.ErrInstanceLocked) {
		return fail(fmt.Errorf("another aevumair instance for merchant %s is using this database", cfg.Merchant.Hex()))
	}
	if err != nil {
		return fail(err)
	}
	defer lock.Release()
	// The lock lives on that connection: losing it lets another instance of
	// this merchant key start, so this one stops.
	lockLost := lock.Monitor(5 * time.Second)

	c, err := chain.Dial(sigCtx, config.Config{RPCURL: cfg.RPCURL, ChainID: cfg.ChainID, DeploymentsPath: cfg.DeploymentsPath})
	if err != nil {
		return fail(err)
	}
	defer c.Eth.Close()
	st, err := store.Open(sigCtx, cfg.DatabaseURL)
	if err != nil {
		return fail(err)
	}
	defer st.Close()
	if err := aevumair.Migrate(sigCtx, st.Pool()); err != nil {
		return fail(err)
	}

	ch := aevumair.NewEVMChain(c, cfg.MerchantKey, aevumair.EVMOptions{TxTimeout: cfg.TxTimeout, Logger: log})
	svc, err := aevumair.New(aevumair.Deps{Config: cfg, DB: st.Pool(), Duffel: dc, Chain: ch, Logger: log})
	if err != nil {
		return fail(err)
	}
	log.Info("aevumair starting", "config", cfg)

	g, gctx := errgroup.WithContext(sigCtx)
	srv := aevumair.NewHTTPServer(gctx, cfg.HTTPAddr, svc.Handler())
	g.Go(func() error { return svc.RunFulfil(gctx) })
	g.Go(func() error { return svc.RunRelease(gctx) })
	g.Go(func() error { return svc.RunSweep(gctx) })
	g.Go(func() error {
		select {
		case <-lockLost:
			log.Error("instance lock connection lost; stopping (the merchant lock is gone)")
			return errors.New("instance lock connection lost")
		case <-gctx.Done():
			return nil
		}
	})
	g.Go(func() error {
		log.Info("http listening", "addr", cfg.HTTPAddr, "address", cfg.Merchant.Hex())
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
		return nil
	})
	if err := g.Wait(); err != nil {
		return fail(err)
	}
	log.Info("shut down cleanly")
	return 0
}
