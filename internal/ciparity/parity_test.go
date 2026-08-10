package ciparity

import (
	"context"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"os"
	"path/filepath"
	"testing"
)

func wf(t *testing.T, root, name, body string) {
	t.Helper()
	p := filepath.Join(root, ".github", "workflows", name)
	os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}
func TestParseWorkflowCommandsAndVersions(t *testing.T) {
	root := t.TempDir()
	wf(t, root, "ci.yml", `jobs:
  test:
    steps:
      - uses: actions/setup-go@v5
        with:
          go-version: "1.23"
      - uses: actions/setup-node@v4
        with:
          node-version: 22
      - run: go test ./...
      - run: |
          go vet ./...
          npm test
`)
	r, err := Analyze(context.Background(), root, map[string]config.CheckConfig{"go-test": {Command: config.CommandConfig{Executable: "go", Args: []string{"test", "./..."}}}, "missing": {Command: config.CommandConfig{Executable: "semgrep", Args: []string{"scan"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.CICommands) != 3 {
		t.Fatalf("%v", r.CICommands)
	}
	if len(r.MissingChecks) != 1 || r.MissingChecks[0].CheckID != "missing" {
		t.Fatalf("%+v", r.MissingChecks)
	}
}
func TestNoWorkflowsIsNonFatal(t *testing.T) {
	r, err := Analyze(context.Background(), t.TempDir(), nil)
	if err != nil || len(r.Warnings) != 1 {
		t.Fatalf("%+v %v", r, err)
	}
}
func TestVersionCompatible(t *testing.T) {
	cases := []struct {
		tool, ci, local string
		want            bool
	}{{"node", "22", "v22.16.0", true}, {"node", "20", "v22.0.0", false}, {"go", "1.23", "go version go1.23.2 linux/amd64", true}, {"go", "1.24", "go version go1.23.2 linux/amd64", false}, {"python", "3.12", "Python 3.12.4", true}}
	for _, c := range cases {
		if got := versionCompatible(c.tool, c.ci, c.local); got != c.want {
			t.Errorf("%+v got %v", c, got)
		}
	}
}
func TestNormalizeCommand(t *testing.T) {
	if got := normalizeCommand("  GO   TEST ./... "); got != "go test ./..." {
		t.Fatal(got)
	}
}
