// Command errand is the Errand backend entrypoint.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"

	"github.com/UranusLin/errand-pay/core/store"
)

const usage = `usage: errand <command>

commands:
  serve     run the API server and chain indexer
  migrate   apply database migrations
`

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
		_, _ = fmt.Fprintf(stderr, "errand %s: not implemented yet\n", args[0])
		return 1
	case "migrate":
		return migrate(stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "errand: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// migrate applies the embedded migrations to ERRAND_DATABASE_URL.
func migrate(stderr io.Writer) int {
	url := os.Getenv("ERRAND_DATABASE_URL")
	if url == "" {
		_, _ = fmt.Fprintln(stderr, "errand migrate: ERRAND_DATABASE_URL is required")
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	s, err := store.Open(ctx, url)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "errand migrate: %v\n", err)
		return 1
	}
	defer s.Close()
	if err := store.Migrate(ctx, s.Pool()); err != nil {
		_, _ = fmt.Fprintf(stderr, "errand migrate: %v\n", err)
		return 1
	}
	_, _ = fmt.Fprintln(stderr, "errand migrate: database is up to date")
	return 0
}
