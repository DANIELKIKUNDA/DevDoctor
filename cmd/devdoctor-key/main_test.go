package main

import (
	"bytes"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"crypto/ed25519"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/license/infrastructure"
)

func TestSell(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cles")
	var out bytes.Buffer
	if err := prepare(dir, &out); err != nil {
		t.Fatal(err)
	}
	secret, _ := os.ReadFile(filepath.Join(dir, privateFile))
	if strings.Contains(out.String(), strings.TrimSpace(string(secret))) {
		t.Fatal("private key shown")
	}
	if prepare(dir, &out) == nil {
		t.Fatal("the key of earlier sales was replaced")
	}
	key, err := private(dir)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2027, 1, 31, 8, 0, 0, 0, time.UTC)
	for answers, kind := range map[string]domain.Kind{"1\r\n=Paul, K\r\nabcd-efgh-ijkl-mnop\r\n\r\n": domain.Machine, "2\n6\n": domain.Skill} {
		out.Reset()
		if err := sell(dir, strings.NewReader(answers), &out, now); err != nil {
			t.Fatal(err)
		}
		text := regexp.MustCompile(`DEVDOCTOR-\S+`).FindString(out.String())
		l, err := infrastructure.Signature{Public: key.Public().(ed25519.PublicKey)}.Open(text)
		if err != nil || l.Kind != kind || !l.Issued.Equal(now) {
			t.Fatal(l, err)
		}
	}
	for _, bad := range []string{"", "3\n", "1\nPaul\nABC\n\n", "1\n\nABCDEFGHIJKLMNOP\n\n", "2\n0\n", "2\nx\n"} {
		if sell(dir, strings.NewReader(bad), &out, now) == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	sales, _ := os.ReadFile(filepath.Join(dir, salesFile))
	if strings.Count(string(sales), "\n") != 2 || !strings.Contains(string(sales), `"'=Paul, K"`) || strings.Contains(string(sales), "DEVDOCTOR-") {
		t.Fatalf("%s", sales)
	}
}
