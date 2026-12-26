package architecture

import (
	"context"
	"os/exec"
)

// Cycle detection may inspect installed Go modules but never initiates a
// download, loads a different toolchain or inherits execution flags.
func goCycleCommand(ctx context.Context, root string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "go", "list", "./...")
	cmd.Dir = root
	cmd.Env = append(cmd.Environ(),
		"GOPROXY=off", "GONOPROXY=none", "GOSUMDB=off", "GOPRIVATE=",
		"GOTOOLCHAIN=local", "GOVCS=*:off", "GOENV=off", "GOFLAGS=")
	return cmd
}
