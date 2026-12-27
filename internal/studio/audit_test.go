package studio

import (
	"encoding/json"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/audit"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStaticAuditBoundToProjectAndReadOnly(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	for _, p := range []string{root, other} {
		if e := os.Mkdir(filepath.Join(p, "application"), 0700); e != nil {
			t.Fatal(e)
		}
	}
	src := filepath.Join(other, "application", "isolated.py")
	data := []byte("def fee(price, quantity):\n    return price * quantity\n")
	if e := os.WriteFile(src, data, 0600); e != nil {
		t.Fatal(e)
	}
	c, e := newCatalog([]string{root, other})
	if e != nil {
		t.Fatal(e)
	}
	host, prefix := "127.0.0.1:49199", "/session/"
	h := c.handler(host, prefix)
	call := func(method, path, origin, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+prefix+path, strings.NewReader(body))
		r.Header.Set("Origin", origin)
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	p := `{"kind":"business","policy":{}}`
	for _, v := range []struct {
		method, path, origin, body string
		code                       int
	}{{"POST", "audit-static", "http://wrong", p, 403}, {"GET", "audit-static", "http://" + host, p, 403}, {"POST", "audit-static", "http://" + host, `{"kind":"behavior","policy":{}}`, 400}, {"POST", "audit-static", "http://" + host, `{"kind":"business","policy":{"roots":["../"]}}`, 400}, {"POST", "audit-static", "http://" + host, `{"kind":"business","policy":{},"project":"outside"}`, 400}} {
		if w := call(v.method, v.path, v.origin, v.body); w.Code != v.code {
			t.Fatalf("unsafe request accepted: %d wanted %d: %s", w.Code, v.code, w.Body.String())
		}
	}
	w := call("POST", "project/1/audit-static", "http://"+host, p)
	var result audit.Summary
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || strings.Contains(w.Body.String(), other) {
		t.Fatalf("bound audit %d %s", w.Code, w.Body.String())
	}
	w = call("POST", "audit-static", "http://"+host, p)
	if w.Code != 200 || strings.Contains(w.Body.String(), "isolated.py") {
		t.Fatalf("cross project report: %s", w.Body.String())
	}
	if after, e := os.ReadFile(src); e != nil || string(after) != string(data) {
		t.Fatal("project was modified")
	}
	c.mu.Lock()
	w = call("POST", "audit-static", "http://"+host, p)
	c.mu.Unlock()
	if w.Code != 409 {
		t.Fatal("concurrent audit accepted")
	}
}
