// Command hutch prepares GitHub pull requests for AI-assisted review.
package main

import (
	"os"

	"github.com/ernilambar/hutch/internal/cli"
	"github.com/ernilambar/hutch/internal/exit"
)

// version is overridable at build time via -ldflags "-X main.version=...".
var version = "0.1.0"

func main() {
	if err := cli.Run(version, os.Args[1:], os.Stdout, os.Stderr, cli.DefaultOptions()); err != nil {
		os.Exit(exit.Code(err))
	}
}
