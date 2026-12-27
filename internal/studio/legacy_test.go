package studio

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func legacyFixture(t *testing.T) (*legacyLoader, string, string, []byte, func(...string) string) {
	t.Helper()
	c, _, preview, base, store, git := graphicalFixture(t)
	policy := filepath.Join(store, "edusync-architecture.yaml")
	manifest := filepath.Join(store, "edusync-approbation.json")
	if e := os.WriteFile(policy, []byte(preview.YAML), 0600); e != nil {
		t.Fatal(e)
	}
	data, e := json.MarshalIndent([]approval{{Project: c.roots[0].root, Base: base, Policy: policy, Digest: preview.SHA256}}, "", "  ")
	if e != nil {
		t.Fatal(e)
	}
	data = append(data, '\n')
	if e = os.WriteFile(manifest, data, 0600); e != nil {
		t.Fatal(e)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	return &legacyLoader{manifest: manifest, storeBase: store}, base, digest, data, git
}

func legacyCall(l *legacyLoader, method, path, origin string, b []byte) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://"+graphicalHost+graphicalPrefix+path, bytes.NewReader(b))
	if method == "POST" {
		r.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	l.handler(graphicalHost, graphicalPrefix).ServeHTTP(w, r)
	return w
}

func legacyInput(digest string) []byte {
	b, _ := json.Marshal(struct {
		Digest  string `json:"manifest_sha256"`
		Confirm bool   `json:"confirm"`
	}{digest, true})
	return b
}

func TestLegacyGraphicalOpenUsesOriginalPinnedFiles(t *testing.T) {
	l, base, digest, original, git := legacyFixture(t)
	allowed := false
	calls := 0
	l.confirm = func(_ context.Context, recap string) (bool, error) {
		calls++
		if !strings.Contains(recap, digest) || !strings.Contains(recap, base) {
			t.Fatal("native recap missing pins")
		}
		return allowed, nil
	}
	origin := "http://" + graphicalHost
	w := legacyCall(l, "GET", "", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "legacy-digest") {
		t.Fatal(w.Body.String())
	}
	if w = legacyCall(l, "GET", "inventory", "", nil); w.Code != 404 {
		t.Fatal("candidate exposed before digest")
	}
	if w = legacyCall(l, "POST", "open-legacy", "http://external.example", legacyInput(digest)); w.Code != 403 {
		t.Fatal("foreign origin accepted")
	}
	if w = legacyCall(l, "POST", "open-legacy", origin, legacyInput("not-a-digest")); w.Code != 400 {
		t.Fatal("invalid digest accepted")
	}
	if w = legacyCall(l, "POST", "open-legacy", origin, legacyInput(strings.Repeat("0", 64))); w.Code != 409 {
		t.Fatal("wrong digest accepted")
	}
	if calls != 0 {
		t.Fatal("native dialog before validating manifest")
	}
	bad := []byte(fmt.Sprintf(`{"manifest_sha256":%q,"confirm":true,"manifest":"other.json"}`, digest))
	if w = legacyCall(l, "POST", "open-legacy", origin, bad); w.Code != 400 {
		t.Fatal("arbitrary manifest path accepted")
	}
	w = legacyCall(l, "POST", "open-legacy", origin, legacyInput(digest))
	if w.Code != 409 || calls != 1 || l.catalog != nil {
		t.Fatal("native refusal accepted")
	}
	allowed = true
	w = legacyCall(l, "POST", "open-legacy", origin, legacyInput(digest))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "\"opened\":true") || calls != 2 || l.catalog == nil {
		t.Fatal(w.Body.String())
	}
	w = legacyCall(l, "GET", "", "", nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "home-panel") {
		t.Fatal("normal Studio not opened")
	}
	w = legacyCall(l, "GET", "approval-state", "", nil)
	var state graphicalState
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &state) != nil || !state.Approved || state.Manifest != l.manifest || state.Digest != digest || !strings.Contains(state.Command, "review-approved") {
		t.Fatal(w.Body.String())
	}
	if got, e := os.ReadFile(l.manifest); e != nil || !bytes.Equal(original, got) {
		t.Fatal("RC1 manifest modified")
	}
	if entries, e := os.ReadDir(l.storeBase); e != nil || len(entries) != 2 {
		t.Fatal("new approval created")
	}
	if git("status", "--short") != "" {
		t.Fatal("candidate modified")
	}
}

func TestLegacyGraphicalRejectsTamperDuringDialog(t *testing.T) {
	l, _, digest, original, _ := legacyFixture(t)
	l.confirm = func(context.Context, string) (bool, error) {
		return true, os.WriteFile(l.manifest, append(original, '\n'), 0600)
	}
	w := legacyCall(l, "POST", "open-legacy", "http://"+graphicalHost, legacyInput(digest))
	if w.Code != 409 || l.catalog != nil {
		t.Fatal("tampered manifest accepted")
	}
}

func TestManagedApprovalCannotTrustRelocatedName(t *testing.T) {
	c, _, preview, base, store, _ := graphicalFixture(t)
	c.graphical = &graphicalOwner{storeBase: store}
	_, saved, e := c.saveGraphical(c.roots[0].root, base, []byte(preview.YAML))
	if e != nil {
		t.Fatal(e)
	}
	managed := filepath.Join(store, "VolcanoTech", "DevDoctor", desktopStoreName)
	if !isManagedApproval(saved.Manifest, managed) {
		t.Fatal("managed manifest not recognized")
	}
	moved := filepath.Join(store, filepath.Base(saved.Manifest))
	if e = os.Rename(saved.Manifest, moved); e != nil {
		t.Fatal(e)
	}
	if isManagedApproval(moved, managed) {
		t.Fatal("standalone self-named manifest trusted")
	}
}

func TestLegacyGraphicalBrowser(t *testing.T) {
	if os.Getenv("DEVDOCTOR_GRAPHICAL_BROWSER") != "1" {
		t.Skip("opt-in real Chromium browser acceptance")
	}
	l, base, digest, original, git := legacyFixture(t)
	var calls atomic.Int32
	l.confirm = func(context.Context, string) (bool, error) { return calls.Add(1) == 2, nil }
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	opened := make(chan string, 1)
	done := make(chan error, 1)
	go func() {
		done <- serveStudioAuto(ctx, l.handler, io.Discard, func(url string) error { opened <- url; return nil })
	}()
	var url string
	select {
	case url = <-opened:
	case e := <-done:
		t.Fatal(e)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	script, e := filepath.Abs(filepath.Join("..", "..", "scripts", "test-studio-legacy-browser.cjs"))
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.CommandContext(ctx, "node", script, url, base, digest)
	output, e := cmd.CombinedOutput()
	if e != nil {
		t.Fatalf("legacy browser flow: %v\n%s", e, output)
	}
	cancel()
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 2 {
		t.Fatalf("native callbacks: %d", calls.Load())
	}
	if git("status", "--short") != "" {
		t.Fatal("candidate modified")
	}
	if got, e := os.ReadFile(l.manifest); e != nil || !bytes.Equal(original, got) {
		t.Fatal("manifest modified")
	}
	t.Log(string(output))
}
