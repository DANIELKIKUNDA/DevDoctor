package behavioraudit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fixtureGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git fixture: %v %s", err, out)
	}
	return strings.TrimSpace(string(out))
}
func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}
func newFixture(t *testing.T) (string, string, string) {
	t.Helper()
	root := t.TempDir()
	write(t, filepath.Join(root, "result.json"), `{"amount":100,"status":"ok"}`)
	write(t, filepath.Join(root, "app.txt"), "fictitious application")
	write(t, filepath.Join(root, ".gitattributes"), "result.json export-ignore\n")
	write(t, filepath.Join(root, ".gitignore"), "ignored.txt\n")
	fixtureGit(t, root, "init", "-q")
	fixtureGit(t, root, "config", "core.autocrlf", "false")
	fixtureGit(t, root, "add", ".")
	fixtureGit(t, root, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "base")
	base := fixtureGit(t, root, "rev-parse", "HEAD")
	return root, base, t.TempDir()
}
func zero() *int { x := 0; return &x }
func contractFile(t *testing.T, owner, base, image, harness string, scenarios []Scenario) (string, string) {
	t.Helper()
	hpath := filepath.Join(owner, "harness.sh")
	write(t, hpath, harness)
	c := Contract{Version: 1, BaseCommit: base, ImageID: image, Harness: Harness{Path: "harness.sh", SHA256: digest([]byte(harness))}, Scenarios: scenarios}
	raw, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(owner, "contract.json")
	write(t, path, string(raw))
	return path, digest(raw)
}
func exampleScenario() Scenario {
	return Scenario{ID: "invoice", Input: json.RawMessage(`{"customer":"fixture"}`), ExpectedExit: zero(), Compare: "json", Fields: []string{"/amount", "/status"}, TimeoutSeconds: 5}
}
func fakeImage() string { return "sha256:" + strings.Repeat("1", 64) }

type fixtureRunner struct {
	t     *testing.T
	calls []string
}

func (r *fixtureRunner) observe(_ context.Context, source, harness string, s Scenario) (rawObservation, error) {
	r.t.Helper()
	r.calls = append(r.calls, source)
	if s.ID != "invoice" {
		r.t.Fatal("wrong scenario")
	}
	if _, e := os.Stat(filepath.Join(source, ".git")); !os.IsNotExist(e) {
		r.t.Fatal("Git metadata copied")
	}
	if _, e := os.Stat(filepath.Join(source, "ignored.txt")); !os.IsNotExist(e) {
		r.t.Fatal("ignored source copied")
	}
	if checked, e := os.ReadFile(harness); e != nil || string(checked) != "approved test harness" {
		r.t.Fatal("untrusted harness copy")
	}
	data, e := os.ReadFile(filepath.Join(source, "result.json"))
	if e != nil {
		return rawObservation{exit: -1}, fmt.Errorf("fictitious observation unavailable")
	}
	return rawObservation{exit: 0, output: data, duration: time.Millisecond}, nil
}
func TestBehaviorTrackedSnapshotsAndParity(t *testing.T) {
	root, base, owner := newFixture(t)
	manifest, sha := contractFile(t, owner, base, fakeImage(), "approved test harness", []Scenario{exampleScenario()})
	write(t, filepath.Join(root, "ignored.txt"), "not included")
	r := &fixtureRunner{t: t}
	factory := func(_ context.Context, _, _, _ string) (scenarioRunner, error) { return r, nil }
	rep, err := run(context.Background(), root, manifest, sha, factory)
	if err != nil || rep.Status != "pass" || !rep.SameSnapshot || len(rep.Scenarios) != 1 || rep.Scenarios[0].Status != "pass" || rep.Reason == "" || rep.BaselineSHA256 != rep.CandidateSHA256 {
		t.Fatalf("same snapshot: %+v %v", rep, err)
	}
	if len(r.calls) != 2 || r.calls[0] == r.calls[1] {
		t.Fatalf("not independently isolated: %+v", r.calls)
	}
	for _, p := range r.calls {
		if _, e := os.Stat(p); !os.IsNotExist(e) {
			t.Fatal("temporary snapshot not removed")
		}
	}
	// Changed tracked source, semantically equivalent selected JSON fields.
	write(t, filepath.Join(root, "result.json"), `{"status":"ok","amount":100.0,"debug":"ignored by approved projection"}`)
	rep, err = run(context.Background(), root, manifest, sha, factory)
	if err != nil || rep.Status != "pass" || rep.SameSnapshot || rep.Scenarios[0].Baseline.ComparisonSHA256 != rep.Scenarios[0].Candidate.ComparisonSHA256 || rep.BaselineSHA256 == rep.CandidateSHA256 {
		t.Fatalf("equivalent: %+v %v", rep, err)
	}
	write(t, filepath.Join(root, "result.json"), `{"status":"ok","amount":90}`)
	rep, err = run(context.Background(), root, manifest, sha, factory)
	if err != nil || rep.Status != "failed" || len(rep.Scenarios[0].DifferingFields) != 1 || rep.Scenarios[0].DifferingFields[0] != "/amount" {
		t.Fatalf("changed: %+v %v", rep, err)
	}
	write(t, filepath.Join(root, "result.json"), `{"status":"ok","amount":1,"amount":2}`)
	rep, err = run(context.Background(), root, manifest, sha, factory)
	if err == nil || rep.Status != "error" {
		t.Fatalf("duplicate JSON passed: %+v %v", rep, err)
	}
	write(t, filepath.Join(root, "result.json"), `{"status":"ok"}`)
	rep, err = run(context.Background(), root, manifest, sha, factory)
	if err == nil || rep.Status != "error" {
		t.Fatalf("missing field passed: %+v %v", rep, err)
	}
	write(t, filepath.Join(root, "result.json"), `{"status":"ok","amount":100}`)
	write(t, filepath.Join(root, "new.py"), "new source")
	before := len(r.calls)
	rep, err = run(context.Background(), root, manifest, sha, factory)
	if err == nil || rep.Status != "error" || rep.NonignoredUntracked != 1 || len(r.calls) != before {
		t.Fatalf("untracked addition passed: %+v %v", rep, err)
	}
	if fixtureGit(t, root, "rev-parse", "HEAD") != base {
		t.Fatal("project HEAD modified")
	}
}
func TestBehaviorMalformedContractAndPinnedHarness(t *testing.T) {
	root, base, owner := newFixture(t)
	manifest, sha := contractFile(t, owner, base, fakeImage(), "approved test harness", []Scenario{exampleScenario()})
	if _, err := loadContract(root, manifest, sha); err != nil {
		t.Fatal(err)
	}
	if _, err := loadContract(root, manifest, strings.Repeat("0", 64)); err == nil {
		t.Fatal("wrong manifest pin accepted")
	}
	write(t, filepath.Join(owner, "harness.sh"), "changed")
	if _, err := loadContract(root, manifest, sha); err == nil {
		t.Fatal("changed harness accepted")
	}
	for _, input := range []string{`{"password":"secret"}`, `{"target":"https://production.invalid"}`, `{"token":"abc"}`, `{"x":1,"x":2}`} {
		s := exampleScenario()
		s.Input = json.RawMessage(input)
		manifest, sha = contractFile(t, owner, base, fakeImage(), "approved test harness", []Scenario{s})
		if _, err := loadContract(root, manifest, sha); err == nil {
			t.Fatalf("unsafe input accepted: %s", input)
		}
	}
	s := exampleScenario()
	s.ExpectedExit = nil
	manifest, sha = contractFile(t, owner, base, fakeImage(), "approved test harness", []Scenario{s})
	if _, err := loadContract(root, manifest, sha); err == nil {
		t.Fatal("missing exit contract passed")
	}
	manifest, sha = contractFile(t, owner, base, "busybox:latest", "approved test harness", []Scenario{exampleScenario()})
	if _, err := loadContract(root, manifest, sha); err == nil {
		t.Fatal("mutable image tag accepted")
	}
}
func TestBehaviorCanonicalAndExpectedExit(t *testing.T) {
	s := exampleScenario()
	row := ScenarioReport{Baseline: &Observation{}, Candidate: &Observation{}}
	compareScenario(s, rawObservation{exit: 0, output: []byte(`{"amount":1e2,"status":"ok"}`)}, rawObservation{exit: 0, output: []byte(`{"status":"ok","amount":100.00}`)}, &row)
	if row.Status != "pass" {
		t.Fatalf("canonical numeric equality: %+v", row)
	}
	compareScenario(s, rawObservation{exit: 3, output: []byte(`{"amount":100,"status":"ok"}`)}, rawObservation{exit: 3, output: []byte(`{"amount":100,"status":"ok"}`)}, &row)
	if row.Status != "failed" {
		t.Fatal("equal unexpected failures passed")
	}
	expected := 3
	s.ExpectedExit = &expected
	compareScenario(s, rawObservation{exit: 3, output: []byte(`{"amount":100,"status":"ok"}`)}, rawObservation{exit: 3, output: []byte(`{"amount":100,"status":"ok"}`)}, &row)
	if row.Status != "pass" {
		t.Fatal("explicit expected nonzero exit refused")
	}
	s.Compare = "exact"
	s.Fields = nil
	compareScenario(s, rawObservation{exit: 3, output: []byte("a\n")}, rawObservation{exit: 3, output: []byte("a")}, &row)
	if row.Status != "failed" {
		t.Fatal("different exact byte observations passed")
	}
	for _, data := range [][]byte{[]byte(`{"a":1} true`), []byte(`{"a":1,"a":2}`), []byte{0xff}, []byte(`1e100000`)} {
		if _, err := parseJSON(data); err == nil {
			t.Fatalf("malformed JSON accepted: %q", data)
		}
	}
}
func TestBehaviorUnsafeIndexAndFileLimits(t *testing.T) {
	id := strings.Repeat("a", 40)
	for _, raw := range []string{
		"120000 " + id + " 0\tlink\x00",
		"160000 " + id + " 0\tsubmodule\x00",
		"100644 " + id + " 1\tconflict.py\x00",
		"100644 " + id + " 0\t../escape\x00",
		"100644 " + id + " 0\tFoo/a.py\x00100644 " + id + " 0\tfoo/b.py\x00",
	} {
		if _, err := parseIndex([]byte(raw)); err == nil {
			t.Fatalf("unsafe index accepted: %q", raw)
		}
	}
	if _, err := parseBase([]byte("100644 blob "+id+" 536870913\tlarge.bin\x00"), 40); err == nil {
		t.Fatal("oversized base accepted")
	}
}
func TestBehaviorRuntimeUnavailableIsNotPass(t *testing.T) {
	root, base, owner := newFixture(t)
	manifest, sha := contractFile(t, owner, base, fakeImage(), "approved test harness", []Scenario{exampleScenario()})
	rep, err := run(context.Background(), root, manifest, sha, func(context.Context, string, string, string) (scenarioRunner, error) {
		return nil, fmt.Errorf("local runtime unavailable")
	})
	if err == nil || rep.Status != "error" || len(rep.Scenarios) != 0 {
		t.Fatalf("unavailable runtime: %+v %v", rep, err)
	}
}

// This test runs only against an owner/CI-provisioned local image ID. The
// behavior engine itself neither pulls images nor performs host execution.
func TestDockerBehaviorIntegration(t *testing.T) {
	image := os.Getenv("DEVDOCTOR_BEHAVIOR_DOCKER_IMAGE_ID")
	if image == "" {
		t.Skip("explicitly provisioned local Linux test image required")
	}
	root, _, owner := newFixture(t)
	app := filepath.Join(root, "app.sh")
	write(t, app, `case "$1" in
 invoice) printf '{"amount":100,"status":"ok"}\n' ;;
 rejection) printf '{"error":"missing"}\n'; exit 3 ;;
 wait) sleep 5; printf '{"ok":true}\n' ;;
 *) exit 99 ;;
esac
`)
	fixtureGit(t, root, "add", "app.sh")
	fixtureGit(t, root, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "approved app")
	base := fixtureGit(t, root, "rev-parse", "HEAD")
	harness := `#!/bin/sh
set -eu
[ "$DEVDOCTOR_BEHAVIOR_TEST" = 1 ] || exit 91
[ "$(id -u)" = 65534 ] || exit 92
[ -z "${PRODUCTION_DB_URL:-}" ] || exit 93
if touch /project/forbidden 2>/dev/null; then exit 94; fi
if touch /harness 2>/dev/null; then exit 95; fi
if [ -e /project/.git ]; then exit 96; fi
printf local > /tmp/behavior-test
IFS= read -r input
[ "$input" = '{"customer":"fixture"}' ] || exit 97
exec /bin/sh /project/app.sh "$1"
`
	t.Setenv("PRODUCTION_DB_URL", "postgres://should-not-be-inherited.invalid")
	t.Setenv("DOCKER_HOST", "tcp://must-not-use.invalid:2375")
	s1 := exampleScenario()
	s1.ExpectedOutput = json.RawMessage(`{"amount":100,"status":"ok"}`)
	s2 := exampleScenario()
	s2.ID = "rejection"
	s2.Fields = []string{"/error"}
	rejected := 3
	s2.ExpectedExit = &rejected
	manifest, sha := contractFile(t, owner, base, image, harness, []Scenario{s1, s2})
	// Different tracked code, identical deterministic observed output.
	write(t, app, `case "$1" in
 invoice) printf '{ "status":"ok", "amount":100.0 }\n' ;;
 rejection) printf '{"error":"missing"}\n'; exit 3 ;;
 wait) sleep 5; printf '{"ok":true}\n' ;;
 *) exit 99 ;;
esac
`)
	rep, err := Run(context.Background(), root, manifest, sha)
	if err != nil || rep.Status != "pass" || rep.SameSnapshot || len(rep.Scenarios) != 2 || rep.Scenarios[1].Candidate.ExitCode != 3 {
		t.Fatalf("actual isolated compare: %+v %v", rep, err)
	}
	if _, err = os.Stat(filepath.Join(root, "forbidden")); !os.IsNotExist(err) {
		t.Fatal("host source was modified")
	}
	t.Log("isolated same behavior PASS, expected nonzero exit observed, host credentials absent, read-only mounts verified")
	wrong := s1
	wrong.ExpectedOutput = json.RawMessage(`{"amount":60,"status":"ok"}`)
	badManifest, badSHA := contractFile(t, owner, base, image, harness, []Scenario{wrong})
	rep, err = Run(context.Background(), root, badManifest, badSHA)
	if err != nil || rep.Status != "failed" || len(rep.Scenarios) != 1 || rep.Scenarios[0].Reason != "approved expectation not met" {
		t.Fatalf("identical wrong results must fail: %+v %v", rep, err)
	}
	t.Log("identical wrong outputs rejected against an independent expectation")
	manifest, sha = contractFile(t, owner, base, image, harness, []Scenario{s1, s2})
	write(t, app, `case "$1" in
 invoice) printf '{"amount":90,"status":"ok"}\n' ;;
 rejection) printf '{"error":"missing"}\n'; exit 3 ;;
 wait) sleep 5; printf '{"ok":true}\n' ;;
 *) exit 99 ;;
esac
`)
	rep, err = Run(context.Background(), root, manifest, sha)
	if err != nil || rep.Status != "failed" || len(rep.Scenarios[0].DifferingFields) != 1 || rep.Scenarios[0].DifferingFields[0] != "/amount" {
		t.Fatalf("actual isolated changed behavior: %+v %v", rep, err)
	}
	t.Log("changed behavior correctly failed")
	write(t, app, `case "$1" in
 invoice) printf '{"amount":invalid,"status":"ok"}\n' ;;
 rejection) printf '{"error":"missing"}\n'; exit 3 ;;
 wait) sleep 5; printf '{"ok":true}\n' ;;
 *) exit 99 ;;
esac
`)
	rep, err = Run(context.Background(), root, manifest, sha)
	if err == nil || rep.Status != "error" || rep.Scenarios[0].Status != "error" {
		t.Fatalf("malformed observed output must be incomplete: %+v %v", rep, err)
	}
	t.Log("malformed actual observation refused")

	// A fresh container with a hanging approved scenario must not PASS.
	wait := exampleScenario()
	wait.ID = "wait"
	wait.Fields = nil
	wait.TimeoutSeconds = 1
	manifest, sha = contractFile(t, owner, base, image, harness, []Scenario{wait})
	rep, err = Run(context.Background(), root, manifest, sha)
	if err == nil || rep.Status != "error" || len(rep.Scenarios) != 1 || !strings.Contains(rep.Scenarios[0].Reason, "timed out") {
		t.Fatalf("timeout should be incomplete: %+v %v", rep, err)
	}
	t.Log("timeout refused; fresh container removed by runner")
}
