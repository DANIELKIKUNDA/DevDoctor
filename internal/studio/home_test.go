package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/guard"
)

func homeFixture(t *testing.T) (*home, *httptest.Server, string) {
	t.Helper()
	settings, err := guard.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := &home{store: guard.Store{Dir: filepath.Join(settings, "Projects")}, settings: settings, quit: func() {}, found: map[int]Detection{}, advanced: map[int]http.Handler{}}
	server := httptest.NewUnstartedServer(http.NotFoundHandler())
	prefix := "/" + strings.Repeat("c", 48) + "/"
	server.Config.Handler = h.handler(server.Listener.Addr().String(), prefix)
	server.Start()
	t.Cleanup(server.Close)
	return h, server, server.URL + prefix
}

func homeCall(t *testing.T, server *httptest.Server, url, name string, in any, out any) int {
	t.Helper()
	body, _ := json.Marshal(in)
	req, _ := http.NewRequest("POST", url+"api/"+name, bytes.NewReader(body))
	req.Header.Set("Origin", server.URL)
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if out != nil && res.StatusCode == 200 {
		if err := json.NewDecoder(res.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	return res.StatusCode
}

func TestHomeRejectsOtherOriginsAndUnknownProjects(t *testing.T) {
	h, server, url := homeFixture(t)
	if code := homeCall(t, server, url, "check", homeRequest{ID: 5}, nil); code != http.StatusConflict {
		t.Fatal(code)
	}
	req, _ := http.NewRequest("POST", url+"api/home", strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://example.invalid")
	res, err := http.DefaultClient.Do(req)
	if err != nil || res.StatusCode != http.StatusForbidden {
		t.Fatal(err, res)
	}
	res.Body.Close()
	// With a system window, a typed path is ignored: the owner chooses there.
	chosen := t.TempDir()
	h.pick = func(bool) (string, error) { return chosen, nil }
	var picked struct{ Project Detection }
	if code := homeCall(t, server, url, "pick", homeRequest{Path: t.TempDir()}, &picked); code != 200 || filepath.Base(picked.Project.Path) != filepath.Base(chosen) || !picked.Project.New {
		t.Fatal(code, picked)
	}
	if code := homeCall(t, server, url, "remove", homeRequest{ID: 0}, nil); code != http.StatusConflict {
		t.Fatal("removed without confirmation")
	}
}

// Existing rules are approved as they are, or replaced by an explicit answer.
func TestHomeNeverReplacesRulesSilently(t *testing.T) {
	h, server, url := homeFixture(t)
	root, err := guard.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	put := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"domain", "application", "infrastructure"} {
		put(name+"/a.go", "package "+name+"\n")
	}
	d, err := Detect(context.Background(), root, true)
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := d.Settings(SetupRequest{Model: "detected", Level: "standard"}, true)
	if err != nil {
		t.Fatal(err)
	}
	colleague := guard.Store{Dir: filepath.Join(h.settings, "Colleague")}
	if _, err := colleague.Setup(context.Background(), root, c, guard.Options{}); err != nil {
		t.Fatal(err)
	}
	rules := filepath.Join(root, filepath.FromSlash(guard.ConfigFile))
	before, _ := os.ReadFile(rules)
	h.pick = func(bool) (string, error) { return root, nil }
	answer, asked := false, 0
	h.confirm = func(context.Context, string) (bool, error) { asked++; return answer, nil }
	var picked struct {
		ID     int
		Shared bool
	}
	if code := homeCall(t, server, url, "pick", homeRequest{}, &picked); code != 200 || !picked.Shared {
		t.Fatal(code, picked)
	}
	request := homeRequest{ID: picked.ID, Confirm: true, Setup: SetupRequest{Model: "basic", Level: "standard"}}
	if code := homeCall(t, server, url, "setup", request, nil); code != http.StatusConflict {
		t.Fatal("rules replaced:", code)
	}
	if code := homeCall(t, server, url, "adopt", homeRequest{ID: picked.ID}, nil); code != http.StatusConflict || asked != 0 {
		t.Fatal("approved without a question:", code)
	}
	var reply struct {
		Cancelled bool
		Result    guard.Result
	}
	if homeCall(t, server, url, "adopt", request, &reply); !reply.Cancelled || asked != 1 || len(h.store.List()) != 0 {
		t.Fatal("refusal ignored", reply)
	}
	answer = true
	if homeCall(t, server, url, "adopt", request, &reply); reply.Result.State != guard.Green || reply.Result.Unverified {
		t.Fatal(reply)
	}
	if after, _ := os.ReadFile(rules); !bytes.Equal(before, after) {
		t.Fatal("rules changed")
	}
}

func TestEveryNewProjectModelIsValid(t *testing.T) {
	for language, base := range languageBases {
		for _, model := range newModels(true) {
			for _, level := range []string{"standard", "strict"} {
				c, folders, err := (Detection{New: true}).Settings(SetupRequest{model.ID, level, language}, true)
				if model.ID == "components" && language != "web" {
					if err == nil {
						t.Fatal("components accepted for", language)
					}
					continue
				}
				if err != nil || len(folders) != 4 || !strings.HasPrefix(folders[0], base+"/") {
					t.Fatal(language, model.ID, level, err)
				}
				if p, err := config.ParseArchitecturePolicy([]byte(c.Policy)); err != nil || len(p.Groups) != 4 {
					t.Fatal(err)
				}
			}
		}
	}
	for _, r := range []SetupRequest{{"clean", "none", "web"}, {"clean-python", "strict", "python"}, {"clean", "strict", "ruby"}} {
		if _, _, err := (Detection{New: true}).Settings(r, true); err == nil {
			t.Fatal("accepted", r)
		}
	}
}

func TestDetectionProposesLayers(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"domain", "application", "infrastructure"} {
		if err := os.MkdirAll(filepath.Join(root, "src", name), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "src", name, "a.go"), []byte("package "+name+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Detect(context.Background(), root, false)
	if err != nil || d.New || len(d.Models) != 2 || d.Models[0].ID != "detected" {
		t.Fatal(err, d)
	}
	for _, r := range []SetupRequest{{"detected", "standard", ""}, {"detected", "strict", ""}, {"basic", "standard", ""}, {"basic", "strict", ""}} {
		if _, _, err := d.Settings(r, false); err != nil {
			t.Fatal(r, err)
		}
	}
}

func TestHomeBrowser(t *testing.T) {
	if os.Getenv("DEVDOCTOR_GRAPHICAL_BROWSER") != "1" {
		t.Skip("opt-in real browser acceptance")
	}
	h, _, url := homeFixture(t)
	root, err := guard.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h.pick = func(bool) (string, error) { return root, nil }
	script, _ := filepath.Abs("../../scripts/test-home-browser.cjs")
	out, err := exec.Command("node", script, url, root).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Log(string(out))
	if entries, _ := os.ReadDir(root); len(entries) != 2 { // src and .git: the owner's own content
		t.Fatal("files left after removal", entries)
	}
}
