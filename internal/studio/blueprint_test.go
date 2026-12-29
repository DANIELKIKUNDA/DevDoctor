package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestBlueprintConsent(t *testing.T) {
	dir := t.TempDir()
	c, err := newCatalog([]string{dir})
	if err != nil {
		t.Fatal(err)
	}
	const host = "127.0.0.1:4567"
	ok, calls := false, 0
	h := planHandler(c.roots[0], host, "/token/", func(context.Context, string) (bool, error) {
		calls++
		return ok, nil
	})
	in := planInput{Profile: "clean-python", Lang: "fr", Mode: "direct"}
	send := func(route, origin string, want int) planReply {
		t.Helper()
		b, _ := json.Marshal(in)
		r := httptest.NewRequest("POST", "http://"+host+"/token/"+route, bytes.NewReader(b))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
		var out planReply
		if want == http.StatusOK && json.Unmarshal(w.Body.Bytes(), &out) != nil {
			t.Fatal(w.Body)
		}
		return out
	}
	const origin = "http://" + host
	p := send("preview", origin, 200)
	send("create", origin, 409)
	in.Pin = p.Pin
	send("create", "https://example.invalid", 403)
	in.Mode = "paths"
	send("create", origin, 409)
	in.Mode = "direct"
	send("create", origin, 409)
	if files, e := os.ReadDir(dir); e != nil || len(files) != 0 || calls != 1 {
		t.Fatal("preview, invalid request or cancellation wrote files or confirmed unexpectedly")
	}
	ok = true
	send("create", origin, 200)
	send("create", origin, 409)
	if _, e := readPlan(c.roots[0], p.Pin); e != nil {
		t.Fatal(e)
	}
	if e := os.WriteFile(filepath.Join(dir, "Project", "CLAUDE.md"), []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	send("check", origin, 409)
}

func TestBlueprintProfiles(t *testing.T) {
	for _, profile := range []string{"clean-python", "clean-web", "mvvm", "mvc-python", "components"} {
		for _, mode := range []string{"direct", "paths"} {
			for _, lang := range []string{"fr", "en"} {
				p, err := makePlan(planInput{Profile: profile, Mode: mode, Lang: lang})
				if err != nil {
					t.Fatalf("%s %s %s %v", profile, mode, lang, err)
				}
				if len(p.Roles) != 4 {
					t.Fatal("roles")
				}
			}
		}
	}
}
