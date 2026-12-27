package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/apperr"
	platformfs "github.com/DANIELKIKUNDA/DevDoctor/internal/platform/filesystem"
)

const validConfig = `version: 1
project:
  id: devdoctor
  name: DevDoctor
default_profile: local
execution:
  max_parallel: 2
  state_dir: .devdoctor-state
logging:
  level: info
  format: text
profiles:
  local:
    description: Local workstation
    enabled: true
    execution:
      max_parallel: 3
  ci:
    description: Continuous integration
checks:
  unit:
    adapter: generic
    command:
      executable: go
      args:
        - test
        - ./...
        - https://example.com:443/fixture
      working_dir: .
    depends_on: []
    timeout:
      hard: 10m
    retry:
      max_attempts: 1
    resource_class: cpu
  smoke:
    adapter: generic
    command:
      executable: go
      args: ["version"]
    depends_on: [unit]
policies:
  architecture: .devdoctor/architecture.yaml
  quality: .devdoctor/quality.yaml
  certification: .devdoctor/certification.yaml
`

func TestLoadValidConfigAndResolveProfile(t *testing.T) {
	root := writeProjectConfig(t, validConfig)
	resolved, err := Load(platformfs.New(), root, "")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if resolved.Config.Project.ID != "devdoctor" || resolved.Config.Project.Name != "DevDoctor" {
		t.Fatalf("unexpected project: %#v", resolved.Config.Project)
	}
	if resolved.Profile != "local" {
		t.Fatalf("profile = %q, want local", resolved.Profile)
	}
	if resolved.MaxParallel != 3 {
		t.Fatalf("max parallel = %d, want profile override 3", resolved.MaxParallel)
	}
	if len(resolved.Config.Checks) != 2 {
		t.Fatalf("checks = %d, want 2", len(resolved.Config.Checks))
	}
	args := resolved.Config.Checks["unit"].Command.Args
	if len(args) != 3 || args[2] != "https://example.com:443/fixture" {
		t.Fatalf("unexpected command args: %#v", args)
	}
	wantState := filepath.Join(root, ".devdoctor-state")
	if resolved.StateDir != wantState {
		t.Fatalf("state dir = %q, want %q", resolved.StateDir, wantState)
	}
}

func TestLoadProfileOverride(t *testing.T) {
	root := writeProjectConfig(t, validConfig)
	resolved, err := Load(platformfs.New(), root, "ci")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if resolved.Profile != "ci" || resolved.MaxParallel != 2 {
		t.Fatalf("profile=%q maxParallel=%d", resolved.Profile, resolved.MaxParallel)
	}
}

func TestLoadDerivesSafeProjectID(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  name: "École Daniel / Atelier"
checks: {}
`)
	resolved, err := Load(platformfs.New(), root, "")
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if resolved.Config.Project.ID != "cole-daniel-atelier" {
		t.Fatalf("derived id = %q", resolved.Config.Project.ID)
	}
}

func TestLoadRejectsUnknownKeyWithoutEchoingValue(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  name: DevDoctor
password: SUPER_SECRET_VALUE
`)
	_, err := Load(platformfs.New(), root, "")
	assertCode(t, err, apperr.CodeConfigInvalid)
	appErr, _ := apperr.As(err)
	reason := appErr.Details["reason"]
	if !strings.Contains(reason, "unknown key") {
		t.Fatalf("reason = %q, want unknown key", reason)
	}
	if strings.Contains(reason, "SUPER_SECRET_VALUE") {
		t.Fatalf("error leaked scalar value: %q", reason)
	}
}

func TestLoadRejectsDuplicateKeys(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  name: DevDoctor
  name: Duplicate
`)
	_, err := Load(platformfs.New(), root, "")
	assertCode(t, err, apperr.CodeConfigInvalid)
	appErr, _ := apperr.As(err)
	if !strings.Contains(appErr.Details["reason"], "duplicate key") {
		t.Fatalf("reason = %q", appErr.Details["reason"])
	}
}

func TestLoadRejectsAdvancedYAMLFeatures(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project: &project
  name: DevDoctor
`)
	_, err := Load(platformfs.New(), root, "")
	assertCode(t, err, apperr.CodeConfigInvalid)
}

func TestLoadRejectsShellCommandString(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  name: DevDoctor
checks:
  unsafe:
    adapter: generic
    command: "sh -c 'rm -rf /'"
`)
	_, err := Load(platformfs.New(), root, "")
	assertCode(t, err, apperr.CodeConfigInvalid)
	appErr, _ := apperr.As(err)
	if !strings.Contains(appErr.Details["reason"], "shell command strings are intentionally rejected") {
		t.Fatalf("reason = %q", appErr.Details["reason"])
	}
}

func TestLoadRejectsUnknownDependency(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  name: DevDoctor
checks:
  unit:
    adapter: generic
    command:
      executable: go
    depends_on: [missing]
`)
	_, err := Load(platformfs.New(), root, "")
	assertCode(t, err, apperr.CodeConfigInvalid)
}

func TestLoadRejectsInvalidDuration(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  name: DevDoctor
checks:
  unit:
    adapter: generic
    command:
      executable: go
    timeout:
      hard: forever
`)
	_, err := Load(platformfs.New(), root, "")
	assertCode(t, err, apperr.CodeConfigInvalid)
}

func TestLoadRejectsExternalStateByDefaultAndAllowsExplicitOptIn(t *testing.T) {
	external := filepath.Join(t.TempDir(), "external-state")
	root := writeProjectConfig(t, "version: 1\nproject:\n  name: DevDoctor\nexecution:\n  state_dir: \""+filepath.ToSlash(external)+"\"\nchecks: {}\n")
	_, err := Load(platformfs.New(), root, "")
	assertCode(t, err, apperr.CodeConfigInvalid)

	root = writeProjectConfig(t, "version: 1\nproject:\n  name: DevDoctor\nexecution:\n  state_dir: \""+filepath.ToSlash(external)+"\"\n  allow_external_state_dir: true\nchecks: {}\n")
	resolved, err := Load(platformfs.New(), root, "")
	if err != nil {
		t.Fatalf("explicit external state opt-in rejected: %v", err)
	}
	if resolved.StateDir != filepath.Clean(external) {
		t.Fatalf("state dir = %q, want %q", resolved.StateDir, external)
	}
}

func TestLoadRejectsEscapingOrAbsoluteWorkingDirectory(t *testing.T) {
	for _, wd := range []string{"../../outside", "/tmp/outside", `C:\\outside`, `C:outside`, `\outside`} {
		root := writeProjectConfig(t, "version: 1\nproject:\n  name: DevDoctor\nchecks:\n  unsafe:\n    adapter: generic\n    command:\n      executable: go\n      working_dir: \""+strings.ReplaceAll(wd, `\\`, `\\\\`)+"\"\n")
		_, err := Load(platformfs.New(), root, "")
		assertCode(t, err, apperr.CodeConfigInvalid)
	}
}

func TestLoadRejectsStateInsideVersionedConfig(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  name: DevDoctor
execution:
  state_dir: .devdoctor/state
checks: {}
`)
	_, err := Load(platformfs.New(), root, "")
	assertCode(t, err, apperr.CodeConfigInvalid)
}

func TestLoadRejectsDisabledRequestedProfile(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  name: DevDoctor
profiles:
  ci:
    enabled: false
checks: {}
`)
	_, err := Load(platformfs.New(), root, "ci")
	assertCode(t, err, apperr.CodeProfileInvalid)
}

func TestLoadRejectsUnsupportedVersion(t *testing.T) {
	root := writeProjectConfig(t, `version: 2
project:
  name: DevDoctor
`)
	_, err := Load(platformfs.New(), root, "")
	assertCode(t, err, apperr.CodeConfigVersion)
}

func TestLoadMissingConfig(t *testing.T) {
	_, err := Load(platformfs.New(), t.TempDir(), "")
	assertCode(t, err, apperr.CodeConfigNotFound)
}

func TestParseYAMLRejectsOddIndentAndTabs(t *testing.T) {
	for _, text := range []string{
		"version: 1\n project:\n  name: x\n",
		"version: 1\n\tproject:\n  name: x\n",
	} {
		if _, err := parseYAML([]byte(text)); err == nil {
			t.Fatalf("parseYAML(%q) succeeded, want error", text)
		}
	}
}

func writeProjectConfig(t *testing.T, content string) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, ".devdoctor")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "devdoctor.yaml"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return root
}

func assertCode(t *testing.T, err error, want apperr.Code) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected error code %s, got nil", want)
	}
	if got := apperr.CodeOf(err); got != want {
		t.Fatalf("error code = %s, want %s; err=%v", got, want, err)
	}
}

func TestPreflightPathCannotEscapeProject(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  id: x
  name: X
preflight:
  paths:
    escape:
      path: ../outside
      required: true
`)
	_, err := Load(platformfs.New(), root, "")
	if err == nil || apperr.CodeOf(err) != apperr.CodeConfigInvalid {
		t.Fatalf("expected config-invalid traversal rejection, got %v", err)
	}
}

func TestCertificationPolicyRejectsUnknownEvidenceState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "certification.yaml")
	if err := os.WriteFile(path, []byte(`version: 1
claims:
  tests:
    description: Tests
    blocking: true
    requires: ["check:test"]
    allow_states: ["PROVN"]
`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCertificationPolicy(path); err == nil {
		t.Fatal("unknown evidence state must be rejected instead of silently weakening certification")
	}
}

func TestResourceLimitsAndPriorityAreValidatedAndResolved(t *testing.T) {
	root := writeProjectConfig(t, `version: 1
project:
  name: Resource Project
execution:
  max_parallel: 4
  resource_limits:
    cpu: 2
    database: 1
checks:
  fast:
    adapter: generic
    priority: 25
    resource_class: cpu
    command:
      executable: go
      args: ["version"]
`)
	resolved, err := Load(platformfs.New(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	if resolved.ResourceLimits["cpu"] != 2 || resolved.ResourceLimits["database"] != 1 {
		t.Fatalf("resource limits=%v", resolved.ResourceLimits)
	}
	if resolved.Config.Checks["fast"].Priority != 25 || resolved.Config.Checks["fast"].ResourceClass != "cpu" {
		t.Fatalf("check=%+v", resolved.Config.Checks["fast"])
	}
}

func TestInvalidResourceLimitAndPriorityAreRejected(t *testing.T) {
	for name, body := range map[string]string{
		"zero resource limit": `version: 1
project:
  name: Bad Resource
execution:
  resource_limits:
    cpu: 0
`,
		"priority too high": `version: 1
project:
  name: Bad Priority
checks:
  x:
    adapter: generic
    priority: 101
    command:
      executable: go
`,
	} {
		t.Run(name, func(t *testing.T) {
			root := writeProjectConfig(t, body)
			if _, err := Load(platformfs.New(), root, ""); err == nil {
				t.Fatal("expected configuration validation error")
			}
		})
	}
}
