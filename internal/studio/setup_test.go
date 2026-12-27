package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type promptWriter struct {
	bytes.Buffer
	onConsent func()
}

func (w *promptWriter) WriteString(s string) (int, error) { return w.Write([]byte(s)) }
func (w *promptWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), "Tapez APPROUVER") && w.onConsent != nil {
		w.onConsent()
		w.onConsent = nil
	}
	return w.Buffer.Write(p)
}

func TestStudioSetupConsentAndPinnedReopen(t *testing.T) {
	root := t.TempDir()
	root, e := filepath.EvalSymlinks(root)
	if e != nil {
		t.Fatal(e)
	}
	outer := t.TempDir()
	outer, e = filepath.EvalSymlinks(outer)
	if e != nil {
		t.Fatal(e)
	}
	write := func(p, v string) {
		t.Helper()
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(v), 0600); e != nil {
			t.Fatal(e)
		}
	}
	write(filepath.Join(root, "src/domain/model.py"), "x=1\n")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("git: %v %s", e, b)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-q")
	git("add", ".")
	git("-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "commit", "-qm", "approved")
	base := git("rev-parse", "HEAD")
	policy := filepath.Join(outer, "approved.yaml")
	policyData := "version: 1\nrequire_coverage: true\ngroups:\n  domain:\n    paths: [\"src/domain/**\"]\n"
	write(policy, policyData)
	dest := filepath.Join(outer, "approvals.json")
	input := func(p, b, d, c string) string { return strings.Join([]string{root, "", p, b, d, c, ""}, "\n") }
	var out bytes.Buffer
	run := func(s string) error { out.Reset(); return Setup(context.Background(), strings.NewReader(s), &out) }
	if e = run(input(policy, base, dest, "NON")); e == nil {
		t.Fatal("refusal accepted")
	}
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		t.Fatal("file created on refusal")
	}
	for _, bad := range []string{"HEAD", "main", base[:8], strings.Repeat("0", 40)} {
		if e = run(input(policy, bad, dest, "APPROUVER")); e == nil {
			t.Fatalf("bad base accepted: %s", bad)
		}
	}
	if e = run(input(policy, base, filepath.Join(root, "inside.json"), "APPROUVER")); e == nil {
		t.Fatal("manifest in candidate accepted")
	}
	inside := filepath.Join(root, "policy.yaml")
	write(inside, policyData)
	if e = run(input(inside, base, dest, "APPROUVER")); e == nil {
		t.Fatal("policy in candidate accepted")
	}
	if e = os.Remove(inside); e != nil {
		t.Fatal(e)
	}
	changed := &promptWriter{onConsent: func() { write(policy, policyData+"\n") }}
	if e = Setup(context.Background(), strings.NewReader(input(policy, base, dest, "APPROUVER")), changed); e == nil {
		t.Fatal("policy changed during consent accepted")
	}
	if _, e = os.Lstat(dest); !os.IsNotExist(e) {
		t.Fatal("file created despite changed policy")
	}
	write(policy, policyData)
	if e = run(input(policy, base, dest, "APPROUVER")); e != nil {
		t.Fatalf("setup: %v %s", e, out.String())
	}
	data, e := os.ReadFile(dest)
	if e != nil {
		t.Fatal(e)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	if !strings.Contains(out.String(), digest) || !strings.Contains(out.String(), "studio-open") || !strings.Contains(out.String(), "review-approved") {
		t.Fatal(out.String())
	}
	c, e := loadPinnedCatalog(dest, digest)
	if e != nil || len(c.roots) != 1 || c.approved[0].Base != base {
		t.Fatalf("reopen: %v", e)
	}
	got, pp, sha, e := ApprovedArchitecture(root, dest, digest)
	if e != nil || got != base || pp != policy || sha != fmt.Sprintf("%x", sha256.Sum256([]byte(policyData))) {
		t.Fatalf("agent pins: %v", e)
	}
	if _, _, _, e = ApprovedArchitecture(outer, dest, digest); e == nil {
		t.Fatal("unapproved project accepted")
	}
	if _, e = loadPinnedCatalog(dest, strings.Repeat("0", 64)); e == nil {
		t.Fatal("wrong manifest digest accepted")
	}
	if e = run(input(policy, base, dest, "APPROUVER")); e == nil {
		t.Fatal("overwrite approved manifest")
	}
	actual, e := os.ReadFile(dest)
	if e != nil || !bytes.Equal(data, actual) {
		t.Fatal("original overwritten")
	}
	write(policy, policyData+"\n")
	if _, e = loadPinnedCatalog(dest, digest); e == nil {
		t.Fatal("changed policy accepted")
	}
	write(policy, policyData)
	write(dest, string(data)+"\n")
	if _, e = loadPinnedCatalog(dest, digest); e == nil {
		t.Fatal("changed manifest accepted")
	}
	if git("status", "--short") != "" {
		t.Fatal("project changed")
	}
}
