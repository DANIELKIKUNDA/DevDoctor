package studio

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestStudioProfiles(t *testing.T) {
	for _, tc := range []struct {
		kind string
		dirs []string
	}{
		{"mvvm", []string{"src/views", "src/viewmodels", "src/models", "src/services"}},
		{"mvc", []string{"src/views", "src/controllers", "src/models", "src/services"}},
		{"composants", []string{"src/pages", "src/hooks", "src/components", "src/services"}},
		{"mixed", []string{"api/src/domain", "api/src/application", "api/src/infrastructure", "web/views", "web/models", "web/viewmodels", "web/services"}},
		{"", []string{"src/views", "src/models", "src/controllers", "src/viewmodels"}},
	} {
		t.Run(tc.kind+"-profile", func(t *testing.T) {
			root := t.TempDir()
			for _, dir := range tc.dirs {
				path := filepath.Join(root, dir)
				if err := os.MkdirAll(path, 0700); err != nil {
					t.Fatal(err)
				}
				code := "export const value = 1"
				if filepath.Base(dir) == "views" || filepath.Base(dir) == "components" {
					code = "import {value} from '../services/item'"
				}
				if err := os.WriteFile(filepath.Join(path, "item.ts"), []byte(code), 0600); err != nil {
					t.Fatal(err)
				}
			}
			s, err := Scan(root)
			if err != nil || s.SuggestedPreset != tc.kind || s.Ambiguous != (tc.kind == "") {
				t.Fatalf("%v %v", s.Profiles, err)
			}
			if tc.kind == "" {
				return
			}
			groups := map[string][]string{}
			for _, d := range s.Directories {
				if d.Suggested != "" {
					groups[d.Suggested] = append(groups[d.Suggested], d.Path)
				}
			}
			p := Proposal{Preset: tc.kind, Groups: groups, TypeScriptAST: s.ASTReady, DynamicModules: true}
			out, err := s.Propose(p)
			if err != nil || out.Classified != len(tc.dirs) || len(groups) != len(tc.dirs) {
				t.Fatalf("roles %v: %v", groups, err)
			}
			c, err := newCatalog([]string{root})
			if err != nil {
				t.Fatal(err)
			}
			trial := func(origin, digest string, want int) {
				body, _ := json.Marshal(map[string]any{"proposal": p, "policy_sha256": digest})
				r := httptest.NewRequest("POST", "http://localhost/abc/trial", bytes.NewReader(body))
				r.Header.Set("Origin", origin)
				r.Header.Set("Content-Type", "application/json")
				w := httptest.NewRecorder()
				c.handler("localhost", "/abc/").ServeHTTP(w, r)
				if w.Code != want || (want == 200 && (!bytes.Contains(w.Body.Bytes(), []byte("ARCH_DEPENDENCY_FORBIDDEN")) || !bytes.Contains(w.Body.Bytes(), []byte(`"provisional":true`)))) {
					t.Fatalf("status %d %s", w.Code, w.Body)
				}
			}
			trial("https://example.invalid", out.SHA256, 403)
			trial("http://localhost", "obsolete", 409)
			trial("http://localhost", out.SHA256, 200)
			if len(c.approved) != 0 {
				t.Fatal("trial created approval")
			}
		})
	}
}

func TestStudioLanguageOutsideProject(t *testing.T) {
	root, base := t.TempDir(), t.TempDir()
	c, err := newCatalog([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	c.languageBase = root
	c.rememberLanguage(true)
	if savedLanguage(root, false) {
		t.Fatal("unexpected preference in project")
	}
	c.languageBase = base
	c.rememberLanguage(true)
	if !savedLanguage(base, false) {
		t.Fatal("English preference lost")
	}
	c.rememberLanguage(false)
	if savedLanguage(base, true) {
		t.Fatal("French preference lost")
	}
}

func TestComponentHintIsScoped(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"src/ui", "src/routes", "src/services", "other/src/ui", "other/src/routes"} {
		path := filepath.Join(root, dir)
		if err := os.MkdirAll(path, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "item.ts"), []byte("export const x=1"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("other/package.json", "{}")
	write("package.json", "{invalid")
	if s, err := Scan(root); err != nil || len(s.Profiles) != 0 {
		t.Fatal("malformed package must not imply architecture")
	}
	write("package.json", "{\"dependencies\":{\"react\":\"PRIVATE_VERSION\",\"PRIVATE_MODULE\":\"*\"}}")
	s, err := Scan(root)
	if err != nil || s.SuggestedPreset != "composants" || len(s.Profiles) != 1 || s.Profiles[0].Evidence != "react" || s.Profiles[0].Path != "src" {
		t.Fatalf("manifest scoped incorrectly: %+v %v", s.Profiles, err)
	}
	b, err := json.Marshal(s)
	if err != nil || bytes.Contains(b, []byte("PRIVATE_")) {
		t.Fatal("unexpected manifest content exposed")
	}
}
