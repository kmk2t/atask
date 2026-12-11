// Command atask is a task inbox for agents and humans, backed by SQLite.
package main

import (
	"os"

	"github.com/kmk2t/atask/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], cli.EnvMap(os.Environ()), os.Stdin, os.Stdout, os.Stderr))
}
