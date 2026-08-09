package main

import (
	"os"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/cli"
	platformfs "github.com/DANIELKIKUNDA/DevDoctor/internal/platform/filesystem"
)

func main() {
	runner := cli.New(cli.Dependencies{
		FS:     platformfs.New(),
		Stdout: os.Stdout,
		Stderr: os.Stderr,
	})
	os.Exit(runner.Run(os.Args[1:]))
}
