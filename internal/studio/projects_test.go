package studio

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectCatalogExplicitAndIsolated(t *testing.T) {
	first, _, p := fixture(t)
	second := t.TempDir()
	for name, body := range map[string]string{"other/domain/item.py": "class Item: pass\n", "other/application/use.py": "def use(): pass\n", "other/infra/db.py": "x=1\n", "other/interfaces/api.py": "x=2\n"} {
		path := filepath.Join(second, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, e := newCatalog([]string{first, second})
	if e != nil {
		t.Fatal(e)
	}
	if c.cachedID != -1 {
		t.Fatal("eager scan")
	}
	prefix, host := "/session/", "127.0.0.1:49200"
	h := c.handler(host, prefix)
	request := func(method, path, origin, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://"+host+path, strings.NewReader(body))
		if origin != "" {
			r.Header.Set("Origin", origin)
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	w := request("GET", prefix+"projects", "", "")
	var links []projectLink
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &links) != nil || len(links) != 2 || !links[0].Current || links[1].Current || strings.Contains(w.Body.String(), first) || strings.Contains(w.Body.String(), second) || c.cachedID != -1 {
		t.Fatalf("list: %d %s", w.Code, w.Body.String())
	}
	for _, bad := range []string{"project/2/inventory", "project/01/inventory", "project/-1/inventory", "project/../inventory", "project/1/../inventory"} {
		if w = request("GET", prefix+bad, "", ""); w.Code != 404 {
			t.Fatalf("unsafe %s: %d", bad, w.Code)
		}
	}
	if c.cachedID != -1 {
		t.Fatal("invalid routes scanned")
	}
	if w = request("POST", prefix+"project/1/preview", "https://attacker.test", "{}"); w.Code != 403 || c.cachedID != -1 {
		t.Fatalf("foreign origin: %d", w.Code)
	}
	w = request("GET", prefix+"inventory", "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "src/domain") || c.cachedID != 0 {
		t.Fatalf("first: %d %s", w.Code, w.Body.String())
	}
	w = request("GET", prefix+"project/1/inventory", "", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "other/domain") || strings.Contains(w.Body.String(), "src/domain") || c.cachedID != 1 {
		t.Fatalf("second: %d %s", w.Code, w.Body.String())
	}
	data, _ := json.Marshal(p)
	w = request("POST", prefix+"project/1/preview", "http://"+host, string(data))
	if w.Code != 400 {
		t.Fatalf("foreign project's proposal accepted: %d", w.Code)
	}
	w = request("POST", prefix+"preview", "http://"+host, string(data))
	if w.Code != 200 || c.cachedID != 0 {
		t.Fatalf("first tab rebound: %d %s", w.Code, w.Body.String())
	}
	w = request("GET", prefix+"project/1/projects", "", "")
	if json.Unmarshal(w.Body.Bytes(), &links) != nil || !links[1].Current || links[0].Current {
		t.Fatalf("wrong current project: %s", w.Body.String())
	}
	c.mu.Lock()
	w = request("GET", prefix+"inventory", "", "")
	c.mu.Unlock()
	if w.Code != 409 {
		t.Fatalf("parallel inventory: %d", w.Code)
	}
}

func TestProjectCatalogRejectsUnapprovedOrReplacedRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "project")
	if e := os.Mkdir(root, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e := newCatalog([]string{root, root}); e == nil {
		t.Fatal("duplicate accepted")
	}
	if _, e := newCatalog([]string{filepath.Join(root, "missing")}); e == nil {
		t.Fatal("missing accepted")
	}
	if _, e := newCatalog([]string{""}); e == nil {
		t.Fatal("empty accepted")
	}
	if _, e := newCatalog(make([]string, maxStudioProjects+1)); e == nil {
		t.Fatal("oversized list accepted")
	}
	c, e := newCatalog([]string{root})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = c.snapshot(0); e != nil {
		t.Fatal(e)
	}
	beforeFirst, e := newCatalog([]string{root})
	if e != nil {
		t.Fatal(e)
	}
	if e = os.Rename(root, filepath.Join(parent, "original")); e != nil {
		t.Fatal(e)
	}
	if e = os.Mkdir(root, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e = c.snapshot(0); e == nil {
		t.Fatal("replaced root accepted")
	}
	if _, e = beforeFirst.snapshot(0); e == nil {
		t.Fatal("root replaced before first request accepted")
	}
}
