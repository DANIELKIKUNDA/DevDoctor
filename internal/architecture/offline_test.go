package architecture

import (
	"context"
	"strings"
	"testing"
)

func TestArchitectureGitDisablesLazyFetchAndNetworkTransport(t *testing.T) {
	cmd := gitCommand(context.Background(), t.TempDir(), "rev-parse", "HEAD")
	env := map[string]string{}
	for _, item := range cmd.Env {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			env[strings.ToUpper(key)] = value
		}
	}
	if env["GIT_NO_LAZY_FETCH"] != "1" || env["GIT_TERMINAL_PROMPT"] != "0" {
		t.Fatalf("Git lazy fetch or interactive transport not disabled")
	}
	if value, present := env["GIT_ALLOW_PROTOCOL"]; !present || value != "" {
		t.Fatalf("Git transport whitelist must be empty")
	}
}

func TestArchitectureGoListUsesOfflineProvider(t *testing.T) {
	t.Setenv("GOPROXY", "https://example.invalid")
	t.Setenv("GONOPROXY", "*")
	t.Setenv("GOTOOLCHAIN", "auto")
	t.Setenv("GOFLAGS", "-toolexec=untrusted")
	cmd := goCycleCommand(context.Background(), t.TempDir())
	env := map[string]string{}
	for _, item := range cmd.Env {
		key, value, ok := strings.Cut(item, "=")
		if ok {
			env[strings.ToUpper(key)] = value
		}
	}
	for key, expected := range map[string]string{
		"GOPROXY": "off", "GONOPROXY": "none", "GOSUMDB": "off",
		"GOTOOLCHAIN": "local", "GOVCS": "*:off", "GOENV": "off", "GOFLAGS": "",
	} {
		if actual, present := env[key]; !present || actual != expected {
			t.Fatalf("unexpected %s", key)
		}
	}
}
