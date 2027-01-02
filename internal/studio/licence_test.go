package studio

import (
	"crypto/ed25519"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/application"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/infrastructure"
)

func TestPageAfterTheTrial(t *testing.T) {
	h, server, url := homeFixture(t)
	public, private, _ := ed25519.GenerateKey(nil)
	now := time.Date(2027, 1, 2, 0, 0, 0, 0, time.UTC)
	start := now
	h.licence = &application.Service{Store: infrastructure.Files{filepath.Join(t.TempDir(), "licence.json")}, Keys: infrastructure.Signature{Public: public}, Machine: "ABCD-EFGH-IJKL-MNOP", Released: now, Now: func() time.Time { return now }}
	var page struct{ Licence domain.Status }
	if code := homeCall(t, server, url, "home", homeRequest{}, &page); code != 200 || page.Licence.Days != 14 {
		t.Fatal(code, page)
	}
	now = now.AddDate(0, 0, 15)
	for _, name := range []string{"check", "setup", "adopt", "new", "existing", "pick", "place", "protect", "accept", "restore", "advanced", "plan"} {
		if err := h.allowed(name); err == nil {
			t.Error("allowed after the trial:", name)
		}
	}
	for _, name := range []string{"home", "open", "remove", "unprotect", "lang", "update"} {
		if err := h.allowed(name); err != nil {
			t.Error("the owner is locked in:", name)
		}
	}
	if code := homeCall(t, server, url, "activate-key", homeRequest{Key: "DEVDOCTOR-a.b"}, nil); code != http.StatusConflict {
		t.Fatal(code)
	}
	key, err := infrastructure.Sign(private, domain.Licence{ID: "1", Holder: "Paul", Kind: domain.Machine, Machine: h.licence.Machine, Issued: start, Updates: start.AddDate(1, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	if code := homeCall(t, server, url, "activate-key", homeRequest{Key: key}, nil); code != 200 {
		t.Fatal(code)
	}
	if homeCall(t, server, url, "home", homeRequest{}, &page); page.Licence.State != domain.Active || page.Licence.Holder != "Paul" || h.allowed("check") != nil {
		t.Fatal(page)
	}
}

func TestOnlyTheStrictLevelRefusesNeighbourLoops(t *testing.T) {
	for _, language := range []string{"java", "csharp", "php", "python"} {
		for _, level := range []string{"standard", "strict"} {
			c, _, err := Detection{New: true}.Settings(SetupRequest{Model: "clean", Level: level, Language: language}, false)
			if err != nil {
				t.Fatal(language, level, err)
			}
			want := level == "strict" && language != "python"
			if strings.Contains(c.Policy, "deny_package_cycles: true") != want {
				t.Error(language, level, c.Policy)
			}
		}
	}
}
