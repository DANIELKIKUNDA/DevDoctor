package sandbox

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

type Plan struct {
	CheckID        string   `json:"check_id"`
	Image          string   `json:"image"`
	Network        string   `json:"network"`
	WorkingDir     string   `json:"working_dir"`
	Command        []string `json:"command"`
	DockerArgs     []string `json:"docker_args"`
	ReadOnlySource bool     `json:"read_only_source"`
	Notes          []string `json:"notes,omitempty"`
}
type Result struct {
	Plan     Plan          `json:"plan"`
	ExitCode int           `json:"exit_code"`
	Output   string        `json:"output"`
	Duration time.Duration `json:"duration_ns"`
}

func DefaultImage(c config.CheckConfig) string {
	switch strings.ToLower(c.Adapter) {
	case "typescript", "eslint", "vitest", "jest", "test", "playwright", "npm", "pnpm":
		return "node:20-bookworm-slim"
	case "postgresql":
		return "postgres:16-alpine"
	case "redis":
		return "redis:7-alpine"
	default:
		if c.Command.Executable == "go" {
			return "golang:1.23"
		}
		return "debian:bookworm-slim"
	}
}
func Build(checkID string, c config.CheckConfig, image string) Plan {
	if image == "" {
		image = DefaultImage(c)
	}
	wd := "/workspace"
	if c.Command.WorkingDir != "" {
		wd += "/" + filepath.ToSlash(strings.Trim(c.Command.WorkingDir, "/\\"))
	}
	cmd := append([]string{c.Command.Executable}, c.Command.Args...)
	dockerArgs := []string{"run", "--rm", "--network", "none", "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=256m", "--mount", "type=bind,src=<PROJECT>,dst=/workspace,readonly", "-e", "HOME=/tmp/devdoctor-home", "-e", "XDG_CACHE_HOME=/tmp/devdoctor-cache", "-w", wd, image}
	return Plan{CheckID: checkID, Image: image, Network: "none", WorkingDir: wd, Command: cmd, DockerArgs: dockerArgs, ReadOnlySource: true, Notes: []string{"source is mounted read-only; tools requiring dependency installation or generated files may need a dedicated image"}}
}
func Execute(ctx context.Context, root string, p Plan) Result {
	start := time.Now()
	if _, err := exec.LookPath("docker"); err != nil {
		return Result{Plan: p, ExitCode: -1, Output: "docker executable not found", Duration: time.Since(start)}
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return Result{Plan: p, ExitCode: -1, Output: "cannot resolve project root: " + err.Error(), Duration: time.Since(start)}
	}
	if strings.Contains(rootAbs, ",") {
		return Result{Plan: p, ExitCode: -1, Output: "project path contains a comma unsupported by Docker --mount syntax", Duration: time.Since(start)}
	}
	mount := "type=bind,src=" + rootAbs + ",dst=/workspace,readonly"
	args := []string{"run", "--rm", "--network", p.Network, "--read-only", "--tmpfs", "/tmp:rw,noexec,nosuid,size=256m", "--mount", mount, "-e", "HOME=/tmp/devdoctor-home", "-e", "XDG_CACHE_HOME=/tmp/devdoctor-cache", "-w", p.WorkingDir, p.Image}
	args = append(args, p.Command...)
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Env = append(os.Environ(), "DOCKER_BUILDKIT=1")
	b, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		code = -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
	}
	return Result{Plan: p, ExitCode: code, Output: string(b), Duration: time.Since(start)}
}
func ValidatePlan(p Plan) error {
	if strings.TrimSpace(p.CheckID) == "" || strings.TrimSpace(p.Image) == "" || len(p.Command) == 0 {
		return errors.New("incomplete sandbox plan")
	}
	if p.Network != "none" {
		return fmt.Errorf("unsafe default network %q", p.Network)
	}
	if p.WorkingDir != "/workspace" && !strings.HasPrefix(p.WorkingDir, "/workspace/") {
		return errors.New("working directory escapes workspace")
	}
	return nil
}
