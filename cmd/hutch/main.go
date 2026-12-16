// Command hutch prepares GitHub pull requests for AI-assisted review.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/ernilambar/hutch/internal/cli"
	"github.com/ernilambar/hutch/internal/exit"
)

// version is overridable at build time via -ldflags "-X main.version=...".
var version = "0.1.2"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The first signal cancels the run so cleanup can finish; restoring the
	// default handler lets a second signal stop the process at once.
	go func() {
		<-ctx.Done()
		stop()
	}()
	if err := cli.Run(ctx, version, os.Args[1:], os.Stdout, os.Stderr, cli.DefaultOptions()); err != nil {
		os.Exit(exit.Code(err))
	}
}
