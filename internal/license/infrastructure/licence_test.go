package infrastructure

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/application"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/domain"
)

const mine = "ABCD-EFGH-IJKL-MNOP"

func fixture(t *testing.T) (*application.Service, Files, ed25519.PrivateKey, *time.Time) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	files := Files{filepath.Join(dir, "a", "licence.json"), filepath.Join(dir, "b", "licence.json")}
	now := time.Date(2027, 1, 2, 9, 0, 0, 0, time.UTC)
	return &application.Service{Store: files, Keys: Signature{public}, Machine: mine, Released: now, Now: func() time.Time { return now }}, files, private, &now
}

func sign(t *testing.T, private ed25519.PrivateKey, kind domain.Kind, machine string, issued time.Time) string {
	t.Helper()
	key, err := Sign(private, domain.Licence{ID: "1", Holder: "Élève", Kind: kind, Machine: machine, Issued: issued, Updates: issued.AddDate(1, 0, 0)})
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func TestKeyOpensOneComputer(t *testing.T) {
	s, files, private, now := fixture(t)
	if got := s.Status(); got.State != domain.Trial || got.Days != 14 {
		t.Fatal(got)
	}
	start := *now
	*now = now.AddDate(0, 0, 20)
	if s.Status().Allowed() {
		t.Fatal("trial without end")
	}
	// Losing one copy does not restart the trial.
	for _, name := range files {
		data, _ := os.ReadFile(name)
		os.Remove(name)
		if s.Status().Allowed() {
			t.Fatal("trial restarted without", name)
		}
		os.WriteFile(name, data, 0600)
	}
	if _, err := s.Activate(sign(t, private, domain.Machine, "QQQQ-EFGH-IJKL-MNOP", start)); !errors.Is(err, application.ErrOtherMachine) || s.Status().Allowed() {
		t.Fatal("the key of a colleague opened this computer", err)
	}
	key := sign(t, private, domain.Machine, "abcd efgh ijkl mnop", start)
	if got, err := s.Activate("  " + key[:40] + "\r\n" + key[40:] + "\n"); err != nil || got.State != domain.Active || got.Holder != "Élève" {
		t.Fatal(got, err)
	}
	// A wrong key never removes the good one, and the files copied elsewhere open nothing.
	if _, err := s.Activate("DEVDOCTOR-x.y"); !errors.Is(err, ErrKey) || s.Status().State != domain.Active {
		t.Fatal(err, s.Status())
	}
	s.Machine = "QQQQ-EFGH-IJKL-MNOP"
	if got := s.Status(); got.Allowed() || got.State != domain.OtherMachine {
		t.Fatal("copied files opened another computer", got)
	}
}

func TestSkillKeyOpensAnyComputer(t *testing.T) {
	s, _, private, now := fixture(t)
	start := *now
	*now = now.AddDate(0, 2, 0)
	if _, err := s.Activate(sign(t, private, domain.Skill, "", start)); err != nil || s.Status().State != domain.Active {
		t.Fatal(err)
	}
	s.Released = start.AddDate(2, 0, 0)
	if _, err := s.Activate(sign(t, private, domain.Skill, "", start)); !errors.Is(err, application.ErrOutdated) {
		t.Fatal(err)
	}
}

func TestForgedKeysAreRefused(t *testing.T) {
	_, _, private, now := fixture(t)
	_, other, _ := ed25519.GenerateKey(nil)
	check := Signature{private.Public().(ed25519.PublicKey)}
	good := sign(t, private, domain.Machine, mine, *now)
	body, mark, _ := strings.Cut(strings.TrimPrefix(good, keyPrefix), ".")
	data, _ := base64.RawURLEncoding.DecodeString(body)
	changed := base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(data), "ABCD", "QQQQ", 1)))
	for name, key := range map[string]string{
		"empty": "", "other publisher": sign(t, other, domain.Machine, mine, *now), "changed computer": keyPrefix + changed + "." + mark,
		"no signature": keyPrefix + body + ".", "cut": good[:len(good)-4], "no prefix": strings.TrimPrefix(good, keyPrefix), "huge": keyPrefix + strings.Repeat("A", 9000) + "." + mark,
	} {
		if _, err := check.Open(key); err == nil {
			t.Error(name)
		}
	}
	if _, err := (Signature{}).Open(good); err == nil {
		t.Error("no public key")
	}
	if _, err := Sign(private, domain.Licence{ID: "1", Holder: "A", Kind: domain.Machine, Machine: "ABC", Issued: *now, Updates: now.AddDate(1, 0, 0)}); err == nil {
		t.Error("a key was signed for an impossible computer")
	}
}

func TestDamagedAndClosedFolders(t *testing.T) {
	s, files, _, _ := fixture(t)
	s.Status()
	os.WriteFile(files[0], []byte("{"), 0600)
	if got := s.Status(); got.Days != 14 {
		t.Fatal(got)
	}
	// An assistant may run in a closed environment where nothing can be written.
	blocked := filepath.Join(t.TempDir(), "file")
	os.WriteFile(blocked, nil, 0600)
	s.Store = Files{filepath.Join(blocked, "licence.json")}
	if !s.Status().Allowed() {
		t.Fatal("a closed folder stopped the work")
	}
}

func TestMachineCode(t *testing.T) {
	code := MachineCode()
	if code != MachineCode() || code != "" && !regexp.MustCompile(`^([A-Z2-7]{4}-){3}[A-Z2-7]{4}$`).MatchString(code) {
		t.Fatal(code)
	}
	if id := systemID(); id != "" && strings.Contains(strings.ToLower(code), strings.ToLower(id[:8])) {
		t.Fatal("the code shows the system identifier")
	}
	if codeOf("A ") != codeOf("a") || codeOf("a") == codeOf("b") || codeOf(" ") != "" {
		t.Fatal("unstable code")
	}
	if s, err := Local(time.Now()); err != nil || len(s.Keys.(Signature).Public) != ed25519.PublicKeySize {
		t.Fatal(err)
	}
}
