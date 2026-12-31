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
				c, folders, err := (Detection{New: true}).Settings(SetupRequest{Model: model.ID, Level: level, Language: language}, true)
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
	for _, r := range []SetupRequest{{Model: "clean", Level: "none", Language: "web"}, {Model: "clean-python", Level: "strict", Language: "python"}, {Model: "clean", Level: "strict", Language: "ruby"}} {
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
	for _, r := range []SetupRequest{{Model: "detected", Level: "standard", Language: ""}, {Model: "detected", Level: "strict", Language: ""}, {Model: "basic", Level: "standard", Language: ""}, {Model: "basic", Level: "strict", Language: ""}} {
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

// The V1.1 journeys in a real browser: both paths, the three lights, both
// languages, the protections, small screens and the keyboard.
func TestHomeJourneysBrowser(t *testing.T) {
	if os.Getenv("DEVDOCTOR_GRAPHICAL_BROWSER") != "1" {
		t.Skip("opt-in real browser acceptance")
	}
	h, _, url := homeFixture(t)
	folder, err := guard.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// The browser script plays the owner: it writes the answer of the system window.
	answer := filepath.Join(t.TempDir(), "answer")
	h.pick = func(bool) (string, error) {
		data, err := os.ReadFile(answer)
		return string(data), err
	}
	script, _ := filepath.Abs("../../scripts/test-home-journeys.cjs")
	out, err := exec.Command("node", script, url, folder, answer).CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	t.Log(string(out))
}

func TestNewProjectRefusesBadNamesAndExistingWork(t *testing.T) {
	h, server, url := homeFixture(t)
	parent := t.TempDir()
	h.pick = func(bool) (string, error) { return parent, nil }
	var place struct {
		ID    int
		Empty bool
	}
	if homeCall(t, server, url, "place", homeRequest{}, &place); !place.Empty {
		t.Fatal(place)
	}
	for _, name := range []string{"", ".", "..", "../x", `a\b`, "a/b", "CON", "nul.txt", "x ", "a:b"} {
		if code := homeCall(t, server, url, "new", homeRequest{ID: place.ID, Name: name}, nil); code != http.StatusConflict {
			t.Fatal("accepted", name, code)
		}
	}
	work := filepath.Join(parent, "shop")
	if err := os.MkdirAll(work, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "main.py"), []byte("x = 1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		ID       int
		Existing bool
	}
	if homeCall(t, server, url, "new", homeRequest{ID: place.ID, Name: "shop"}, &reply); !reply.Existing {
		t.Fatal("existing work not recognized")
	}
	setup := homeRequest{ID: reply.ID, Confirm: true, Setup: SetupRequest{Model: "clean", Level: "standard", Language: "python"}}
	if code := homeCall(t, server, url, "setup", setup, nil); code != http.StatusConflict {
		t.Fatal("installed over existing work", code)
	}
	// A folder that fills up between the summary and the activation is refused.
	reply.Existing = false
	if homeCall(t, server, url, "new", homeRequest{ID: place.ID, Name: "late"}, &reply); reply.Existing {
		t.Fatal(reply)
	}
	late := filepath.Join(parent, "late")
	if err := os.Mkdir(late, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(late, "note.txt"), []byte("mine"), 0644); err != nil {
		t.Fatal(err)
	}
	setup.ID = reply.ID
	if code := homeCall(t, server, url, "setup", setup, nil); code != http.StatusConflict {
		t.Fatal("installed in a folder that is no longer empty", code)
	}
	if entries, _ := os.ReadDir(late); len(entries) != 1 {
		t.Fatal(entries)
	}
}

func TestChosenRulesReachTheEngine(t *testing.T) {
	d := Detection{New: true}
	for _, name := range ruleNames {
		language := map[string]string{"sql": "python", "http": "web"}[name]
		if language == "" {
			language = "python"
		}
		policy := func(on bool) string {
			c, _, err := d.Settings(SetupRequest{Model: "clean", Level: "standard", Language: language, Rules: map[string]bool{name: on}}, true)
			if err != nil {
				t.Fatal(name, err)
			}
			if _, err := config.ParseArchitecturePolicy([]byte(c.Policy)); err != nil {
				t.Fatal(name, err)
			}
			return c.Policy
		}
		if policy(true) == policy(false) {
			t.Fatal("this choice changes nothing:", name)
		}
	}
	if _, _, err := d.Settings(SetupRequest{Model: "clean", Level: "standard", Language: "web", Rules: map[string]bool{"magic": true}}, true); err == nil {
		t.Fatal("unknown rule accepted")
	}
}

func TestMessagesKeepOneLanguage(t *testing.T) {
	both := "existing file left unchanged / fichier existant laissé intact : AGENTS.md"
	if got := inLanguage(both, true); got != "existing file left unchanged: AGENTS.md" {
		t.Fatal(got)
	}
	if got := inLanguage(both, false); got != "fichier existant laissé intact : AGENTS.md" {
		t.Fatal(got)
	}
}

// After a move of the program, the first page already shows repaired checks.
func TestMovedProgramIsRepairedBeforeTheFirstPage(t *testing.T) {
	h, server, url := homeFixture(t)
	root, err := guard.Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c, _, err := (Detection{New: true}).Settings(SetupRequest{Model: "clean", Level: "standard", Language: "python"}, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.store.Setup(context.Background(), root, c, guard.Options{Assistants: true, Agents: []string{"cursor"}}); err != nil {
		t.Fatal(err)
	}
	runner := filepath.Join(root, ".devdoctor", "run.sh")
	exe, _ := os.Executable()
	data, _ := os.ReadFile(runner)
	old := bytes.ReplaceAll(data, []byte(filepath.ToSlash(exe)), []byte("/gone/devdoctor"))
	if bytes.Equal(old, data) {
		t.Fatal("the runner does not name the program")
	}
	if err := os.WriteFile(runner, old, 0755); err != nil {
		t.Fatal(err)
	}
	if code := homeCall(t, server, url, "home", homeRequest{Lang: "en"}, nil); code != 200 {
		t.Fatal(code)
	}
	if now, _ := os.ReadFile(runner); !bytes.Contains(now, []byte(filepath.ToSlash(exe))) {
		t.Fatalf("not repaired:\n%s", now)
	}
}
