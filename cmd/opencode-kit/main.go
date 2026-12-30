package main

import (
	"os"

	opencodekit "github.com/cggherasim/opencode-kit"
	"github.com/cggherasim/opencode-kit/internal/cli"
	"github.com/cggherasim/opencode-kit/internal/install"
)

func main() {
	code := cli.Run(os.Args[1:], cli.Options{
		Assets:  opencodekit.Assets,
		Version: opencodekit.EffectiveVersion(),
		Env:     install.EnvFromOS(),
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
	})
	os.Exit(code)
}
