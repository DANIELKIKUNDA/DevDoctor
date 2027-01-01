package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/cli"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/infrastructure"
	platformfs "github.com/DANIELKIKUNDA/DevDoctor/internal/platform/filesystem"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/version"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	licence, err := infrastructure.Local(version.Released)
	if err != nil {
		fmt.Fprintln(os.Stderr, "DevDoctor:", err)
		os.Exit(cli.ExitConfiguration)
	}
	runner := cli.New(cli.Dependencies{
		Context: ctx,
		FS:      platformfs.New(),
		Stdin:   os.Stdin,
		Stdout:  os.Stdout,
		Stderr:  os.Stderr,
		Licence: licence,
	})
	args := os.Args[1:]
	if len(args) == 0 && doubleClicked() {
		args = []string{"home"}
	}
	os.Exit(runner.Run(args))
}
