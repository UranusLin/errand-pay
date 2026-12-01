// Command errand is the Errand backend entrypoint.
package main

import (
	"fmt"
	"io"
	"os"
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
	case "serve", "migrate":
		_, _ = fmt.Fprintf(stderr, "errand %s: not implemented yet\n", args[0])
		return 1
	default:
		_, _ = fmt.Fprintf(stderr, "errand: unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
