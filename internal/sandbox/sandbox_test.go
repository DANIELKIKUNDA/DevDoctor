package sandbox

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"strings"
	"testing"
)

func TestBuildSafeDefaults(t *testing.T) {
	c := config.CheckConfig{Adapter: "typescript", Command: config.CommandConfig{Executable: "npm", Args: []string{"test"}, WorkingDir: "frontend"}}
	p := Build("test", c, "")
	if p.Image != "node:20-bookworm-slim" || p.Network != "none" || p.WorkingDir != "/workspace/frontend" || !p.ReadOnlySource {
		t.Fatalf("%+v", p)
	}
	if err := ValidatePlan(p); err != nil {
		t.Fatal(err)
	}
}
func TestDefaultImages(t *testing.T) {
	cases := map[string]string{"postgresql": "postgres:16-alpine", "redis": "redis:7-alpine", "vitest": "node:20-bookworm-slim"}
	for a, w := range cases {
		if g := DefaultImage(config.CheckConfig{Adapter: a}); g != w {
			t.Errorf("%s=%s", a, g)
		}
	}
	if g := DefaultImage(config.CheckConfig{Command: config.CommandConfig{Executable: "go"}}); g != "golang:1.23" {
		t.Fatal(g)
	}
}
func TestValidateRejectsEscapeAndNetwork(t *testing.T) {
	p := Plan{CheckID: "x", Image: "i", Network: "host", WorkingDir: "/workspace", Command: []string{"x"}}
	if ValidatePlan(p) == nil {
		t.Fatal("network")
	}
	p.Network = "none"
	p.WorkingDir = "/etc"
	if ValidatePlan(p) == nil {
		t.Fatal("escape")
	}
}
func TestExecuteMissingDockerIsExplicit(t *testing.T) {
	p := Plan{CheckID: "x", Image: "i", Network: "none", WorkingDir: "/workspace", Command: []string{"true"}}
	r := Execute(context.Background(), t.TempDir(), p)
	if r.ExitCode == -1 && !strings.Contains(strings.ToLower(r.Output), "docker") {
		t.Fatalf("%+v", r)
	}
}

func TestDockerArgsUseMountFormSafeForWindowsDriveColon(t *testing.T) {
	p := Build("x", config.CheckConfig{Adapter: "generic", Command: config.CommandConfig{Executable: "go", Args: []string{"version"}}}, "")
	joined := strings.Join(p.DockerArgs, " ")
	if strings.Contains(joined, "<PROJECT>:/workspace") || !strings.Contains(joined, "type=bind,src=<PROJECT>,dst=/workspace,readonly") {
		t.Fatalf("unsafe mount rendering: %s", joined)
	}
	if !strings.Contains(joined, "HOME=/tmp/devdoctor-home") {
		t.Fatalf("missing writable sandbox HOME: %s", joined)
	}
}
