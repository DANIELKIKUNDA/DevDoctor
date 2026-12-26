package cli

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestArchitectureTimingsOptIn(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "domain"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "domain", "example.ts"), []byte("export const value = 1;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	initGitProject(t, root)
	cmd := exec.Command("git", "rev-parse", "HEAD")
	cmd.Dir = root
	b, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	policy := []byte("version: 1\nrequire_coverage: true\ngroups:\n  domain:\n    paths: [\"domain/**\"]\nrules: {}\n")
	p := filepath.Join(t.TempDir(), "policy.yaml")
	if err = os.WriteFile(p, policy, 0600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--project", root, "--base", strings.TrimSpace(string(b)), "--format", "agent-json", "architecture", "repair", p, fmt.Sprintf("%x", sha256.Sum256(policy))}
	out, stderr, code := runCLI(t, args)
	if code != ExitOK || stderr != "" {
		t.Fatalf("baseline %d %s %s", code, out, stderr)
	}
	profiled, timingStderr, profiledCode := runCLI(t, append(args, "--timings"))
	if profiledCode != code || profiled != out {
		t.Fatalf("timing changed result %d %s %s %s", profiledCode, profiled, out, timingStderr)
	}
	var measurements struct {
		Command string             `json:"command"`
		Timings map[string]float64 `json:"stages_ms"`
		Total   float64            `json:"total_ms"`
		Counts  map[string]int     `json:"counters"`
	}
	if err := json.Unmarshal([]byte(timingStderr), &measurements); err != nil {
		t.Fatalf("invalid timing stderr: %v %s", err, timingStderr)
	}
	if measurements.Command != "architecture.timings" || measurements.Total <= 0 {
		t.Fatalf("invalid timing report: %+v", measurements)
	}
	for _, k := range []string{"git_reference", "baseline_preparation", "baseline.inventory", "baseline.python", "baseline.typescript", "current.inventory", "current.python", "current.typescript", "comparison", "cleanup"} {
		if _, ok := measurements.Timings[k]; !ok {
			t.Errorf("missing phase %s: %+v", k, measurements)
		}
	}
	if measurements.Counts["git_commands_prepared"] < 5 || measurements.Counts["baseline_files_created"] != 0 || measurements.Counts["baseline_virtual_projection"] != 1 || measurements.Counts["baseline_source_blobs_verified"] != 1 {
		t.Fatalf("incorrect counters %+v", measurements.Counts)
	}
	humanArgs := append([]string(nil), args...)
	humanArgs[5] = "human"
	human, beforeTiming, humanCode := runCLI(t, humanArgs)
	profiledHuman, afterTiming, profiledHumanCode := runCLI(t, append(humanArgs, "--timings"))
	if human != profiledHuman || beforeTiming != "" || profiledHumanCode != humanCode {
		t.Fatalf("human report changed: %d %d %s %s", humanCode, profiledHumanCode, human, profiledHuman)
	}
	for _, phrase := range []string{"Temps du contrôle", "Lecture Git", "Préparation de la référence", "Analyse Python", "Analyse TypeScript", "Comparaison", "Total"} {
		if !strings.Contains(afterTiming, phrase) {
			t.Fatalf("human timing missing %s: %s", phrase, afterTiming)
		}
	}
}
