package workflow

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/gate"
)

const simplePolicy = "version: 1\nrequire_coverage: true\ngroups:\n  domain:\n    paths: [\"src/domain/**\"]\n"

func canonicalTemp(t *testing.T) string {
	t.Helper()
	p, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func writeBytes(t *testing.T, p string, b []byte) {
	t.Helper()
	if e := os.WriteFile(p, b, 0600); e != nil {
		t.Fatal(e)
	}
}
func readBytes(t *testing.T, p string) []byte {
	t.Helper()
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func approvalFixture(t *testing.T) (string, string, Pins) {
	t.Helper()
	root, owner := canonicalTemp(t), canonicalTemp(t)
	p := Pins{Kind: "architecture", ApprovalPath: filepath.Join(owner, "approvals.json"), PolicyPath: filepath.Join(owner, "policy.yaml"),
		BaseCommit: strings.Repeat("c", 40), PolicySHA256: hash([]byte(simplePolicy))}
	writeBytes(t, p.PolicyPath, []byte(simplePolicy))
	raw, _ := json.Marshal([]approvalEntry{{Project: root, Base: p.BaseCommit, Policy: p.PolicyPath, Digest: p.PolicySHA256}})
	p.ApprovalSHA256 = hash(raw)
	writeBytes(t, p.ApprovalPath, raw)
	return root, filepath.Join(owner, "session.json"), p
}
func pinnedObservation(s Session, status, h string, list ...Finding) CheckResult {
	r := observation(s, status, h, list...)
	r.SessionID = s.ID
	r.ExpectedChecks = &s.Checks
	return r
}
func TestSessionLifecycleAndStaleRevision(t *testing.T) {
	root, file, p := approvalFixture(t)
	s, e := Start(root, file, p, 0)
	if e != nil {
		t.Fatal(e)
	}
	initial := readBytes(t, file)
	if _, e = Start(root, file, p, 2); e == nil {
		t.Fatal("existing session overwritten")
	}
	if !bytes.Equal(initial, readBytes(t, file)) {
		t.Fatal("start changed previous session")
	}
	old := pinnedObservation(s, "failed", "1", Finding{Code: "ARCH_SQL_FORBIDDEN", File: "src/domain/a.py", Line: 1})
	d, e := Advance(root, file, p, old)
	if e != nil || d.Action != "correct" || d.Corrections != 1 || d.Rechecks != 0 {
		t.Fatalf("%+v %v", d, e)
	}
	after := readBytes(t, file)
	if _, e = Advance(root, file, p, old); e == nil {
		t.Fatal("stale observation accepted")
	}
	if !bytes.Equal(after, readBytes(t, file)) {
		t.Fatal("stale rejection modified session")
	}
	n, e := Load(root, file, p)
	if e != nil || n.Checks != 1 || n.Corrections != 1 || n.Terminal() {
		t.Fatalf("%+v %v", n, e)
	}
	d, e = Advance(root, file, p, pinnedObservation(n, "pass", "2"))
	if e != nil || d.Action != "review_ready" || d.DeliveryCertified || d.Rechecks != 1 {
		t.Fatalf("%+v %v", d, e)
	}
	n, e = Load(root, file, p)
	if e != nil || !n.Terminal() || n.State != "review_ready" {
		t.Fatalf("%+v %v", n, e)
	}
	after = readBytes(t, file)
	if _, e = Advance(root, file, p, pinnedObservation(n, "pass", "3")); e == nil {
		t.Fatal("terminal session was advanced")
	}
	if !bytes.Equal(after, readBytes(t, file)) {
		t.Fatal("terminal rejection modified session")
	}
}
func TestSessionTamperRejectsChecksumAndHistory(t *testing.T) {
	root, file, p := approvalFixture(t)
	s, e := Start(root, file, p, 2)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Advance(root, file, p, pinnedObservation(s, "failed", "1", Finding{Code: "ARCH_SQL_FORBIDDEN", File: "src/a.py", Line: 1})); e != nil {
		t.Fatal(e)
	}
	good := readBytes(t, file)
	var env envelope
	if e = json.Unmarshal(good, &env); e != nil {
		t.Fatal(e)
	}
	env.Session.Corrections = 0
	raw, _ := json.Marshal(env)
	writeBytes(t, file, append(raw, '\n'))
	if _, e = Load(root, file, p); e == nil {
		t.Fatal("bad checksum accepted")
	}
	// Even a recomputed unkeyed digest does not make inconsistent history
	// and counters valid (but coherent malicious rewrites are not prevented).
	payload, _ := json.Marshal(env.Session)
	env.Integrity = hash(payload)
	raw, _ = json.Marshal(env)
	writeBytes(t, file, append(raw, '\n'))
	if _, e = Load(root, file, p); e == nil {
		t.Fatal("corrupted counter replay accepted")
	}
	writeBytes(t, file, append(good, ' '))
	if _, e = Load(root, file, p); e == nil {
		t.Fatal("noncanonical edit accepted")
	}
	writeBytes(t, file, good)
	if _, e = Load(root, file, p); e != nil {
		t.Fatal(e)
	}
}
func TestSessionRejectsChangedApprovedFilesAndUnsafePaths(t *testing.T) {
	root, file, p := approvalFixture(t)
	if _, e := Start(root, filepath.Join(root, "session.json"), p, 2); e == nil {
		t.Fatal("session inside checkout accepted")
	}
	if _, e := Start(root, p.ApprovalPath, p, 2); e == nil {
		t.Fatal("manifest overwritten")
	}
	if _, e := Start(root, p.PolicyPath, p, 2); e == nil {
		t.Fatal("policy overwritten")
	}
	s, e := Start(root, file, p, 2)
	if e != nil {
		t.Fatal(e)
	}
	good := readBytes(t, file)
	policy := readBytes(t, p.PolicyPath)
	writeBytes(t, p.PolicyPath, append(policy, ' '))
	if _, e = Advance(root, file, p, pinnedObservation(s, "pass", "1")); e == nil {
		t.Fatal("tampered policy accepted")
	}
	if !bytes.Equal(good, readBytes(t, file)) {
		t.Fatal("pin rejection modified session")
	}
	writeBytes(t, p.PolicyPath, policy)
	m := readBytes(t, p.ApprovalPath)
	writeBytes(t, p.ApprovalPath, append(m, ' '))
	if _, e = Load(root, file, p); e == nil {
		t.Fatal("tampered manifest accepted")
	}
	writeBytes(t, p.ApprovalPath, m)
	// A second project in the approved list is also excluded.
	other := canonicalTemp(t)
	raw, _ := json.Marshal([]approvalEntry{
		{Project: root, Base: p.BaseCommit, Policy: p.PolicyPath, Digest: p.PolicySHA256},
		{Project: other, Base: p.BaseCommit, Policy: p.PolicyPath, Digest: p.PolicySHA256}})
	writeBytes(t, p.ApprovalPath, raw)
	p.ApprovalSHA256 = hash(raw)
	if _, e = Start(root, filepath.Join(other, "session.json"), p, 2); e == nil {
		t.Fatal("session in another approved checkout accepted")
	}
}
func TestSessionConcurrentUpdatesAreBounded(t *testing.T) {
	root, file, p := approvalFixture(t)
	var wg sync.WaitGroup
	started := make(chan Session, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s, e := Start(root, file, p, 2); e == nil {
				started <- s
			}
		}()
	}
	wg.Wait()
	close(started)
	if len(started) != 1 {
		t.Fatalf("start winners=%d", len(started))
	}
	s := <-started
	results := make(chan Decision, 2)
	for _, h := range []string{"1", "2"} {
		wg.Add(1)
		go func(h string) {
			defer wg.Done()
			r := pinnedObservation(s, "failed", h, Finding{Code: "ARCH_SQL_FORBIDDEN", File: "src/a.py", Line: 1})
			if d, e := Advance(root, file, p, r); e == nil {
				results <- d
			}
		}(h)
	}
	wg.Wait()
	close(results)
	if len(results) != 1 {
		t.Fatalf("advance winners=%d", len(results))
	}
	n, e := Load(root, file, p)
	if e != nil || n.Checks != 1 || n.Corrections != 1 || n.Rechecks != 0 {
		t.Fatalf("%+v %v", n, e)
	}
	if _, e = os.Stat(file + ".lock"); !os.IsNotExist(e) {
		t.Fatal("lock not removed")
	}
}
func TestSessionSymlinksRefused(t *testing.T) {
	root, file, p := approvalFixture(t)
	s, e := Start(root, file, p, 2)
	if e != nil {
		t.Fatal(e)
	}
	link := filepath.Join(filepath.Dir(file), "linked.json")
	if e = os.Symlink(file, link); e != nil {
		t.Skipf("symlink not available: %v", e)
	}
	if _, e = Load(root, link, p); e == nil {
		t.Fatal("symlink session accepted")
	}
	dir := filepath.Join(filepath.Dir(file), "linkdir")
	if e = os.Symlink(filepath.Dir(file), dir); e != nil {
		t.Skipf("directory symlink not available: %v", e)
	}
	if _, e = Start(root, filepath.Join(dir, "new.json"), p, 2); e == nil {
		t.Fatal("linked parent accepted")
	}
	if _, e = Advance(root, link, p, pinnedObservation(s, "pass", "1")); e == nil {
		t.Fatal("advance symlink accepted")
	}
}
func TestGateSessionVerifiesTrustedInputsAndKind(t *testing.T) {
	root, owner := canonicalTemp(t), canonicalTemp(t)
	p := Pins{Kind: "gate", ApprovalPath: filepath.Join(owner, "gate.json"), PolicyPath: filepath.Join(owner, "policy.yaml"),
		BaseCommit: strings.Repeat("c", 40), PolicySHA256: hash([]byte(simplePolicy))}
	writeBytes(t, p.PolicyPath, []byte(simplePolicy))
	input := filepath.Join(owner, "scanner.conf")
	writeBytes(t, input, []byte("trusted"))
	m := gate.Manifest{Version: 1, BaseCommit: p.BaseCommit, ArchitecturePolicy: "policy.yaml", ArchitectureSHA256: p.PolicySHA256,
		PersistenceNotApplicable: "fictitious test no database",
		TrustedInputs:            []gate.PinnedInput{{Path: "scanner.conf", SHA256: hash([]byte("trusted"))}},
		Checks: []gate.Check{
			{ID: "scanner", Category: "security", Adapter: "generic", Argv: []string{"never-execute-workflow"}, TimeoutSeconds: 10},
			{ID: "unit", Category: "quality", Adapter: "generic", Argv: []string{"never-execute-workflow"}, TimeoutSeconds: 10},
		}}
	raw, _ := json.Marshal(m)
	p.ApprovalSHA256 = hash(raw)
	writeBytes(t, p.ApprovalPath, raw)
	file := filepath.Join(owner, "session.json")
	s, e := Start(root, file, p, 2)
	if e != nil {
		t.Fatal(e)
	}
	r := pinnedObservation(s, "pass", "1")
	r.Kind = "architecture"
	if _, e = Advance(root, file, p, r); e == nil {
		t.Fatal("static result credited as gate result")
	}
	writeBytes(t, input, []byte("changed"))
	if _, e = Advance(root, file, p, pinnedObservation(s, "pass", "1")); e == nil {
		t.Fatal("changed trusted gate input accepted")
	}
	writeBytes(t, input, []byte("trusted"))
	d, e := Advance(root, file, p, pinnedObservation(s, "pass", "1"))
	if e != nil || d.Action != "review_ready" || d.DeliveryCertified || d.Kind != "gate" {
		t.Fatalf("%+v %v", d, e)
	}
}
