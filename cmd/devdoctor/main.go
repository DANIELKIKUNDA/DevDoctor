package main

import (
	"context"
	"os"
	"os/signal"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/cli"
	platformfs "github.com/DANIELKIKUNDA/DevDoctor/internal/platform/filesystem"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	runner := cli.New(cli.Dependencies{
		Context: ctx,
		FS:      platformfs.New(),
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
	})
	os.Exit(runner.Run(os.Args[1:]))
}
