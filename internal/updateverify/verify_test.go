package updateverify

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerify(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "devdoctor")
	os.WriteFile(p, []byte("abc"), 0o644)
	sum := sha256.Sum256([]byte("abc"))
	m := filepath.Join(d, "SHA256SUMS")
	os.WriteFile(m, []byte(fmt.Sprintf("%x  devdoctor\n", sum)), 0o644)
	r, e := Verify(m, p)
	if e != nil || !r.Verified {
		t.Fatalf("%+v %v", r, e)
	}
	os.WriteFile(p, []byte("abcd"), 0o644)
	r, e = Verify(m, p)
	if e != nil || r.Verified {
		t.Fatalf("%+v %v", r, e)
	}
}
func TestMissingEntry(t *testing.T) {
	d := t.TempDir()
	p := filepath.Join(d, "x")
	os.WriteFile(p, []byte("x"), 0o644)
	m := filepath.Join(d, "m")
	os.WriteFile(m, []byte("bad line\n"), 0o644)
	if _, e := Verify(m, p); e == nil {
		t.Fatal("expected")
	}
}

func TestConflictingDuplicateManifestEntriesFailClosed(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "tool.exe")
	os.WriteFile(bin, []byte("x"), 0o600)
	manifest := filepath.Join(root, "SHA256SUMS")
	os.WriteFile(manifest, []byte(strings.Repeat("0", 64)+"  tool.exe\n"+strings.Repeat("1", 64)+"  nested/tool.exe\n"), 0o600)
	if _, err := Verify(manifest, bin); err == nil || !strings.Contains(err.Error(), "conflicting") {
		t.Fatalf("expected conflict, got %v", err)
	}
}

func TestWindowsStyleManifestPathMatchesBasename(t *testing.T) {
	root := t.TempDir()
	bin := filepath.Join(root, "tool.exe")
	data := []byte("x")
	os.WriteFile(bin, data, 0o600)
	h := sha256.Sum256(data)
	manifest := filepath.Join(root, "SHA256SUMS")
	os.WriteFile(manifest, []byte(hex.EncodeToString(h[:])+"  dist\\tool.exe\n"), 0o600)
	r, err := Verify(manifest, bin)
	if err != nil || !r.Verified {
		t.Fatalf("%+v %v", r, err)
	}
}

func FuzzManifestParserNeverPanics(f *testing.F) {
	for _, seed := range []string{
		strings.Repeat("0", 64) + "  tool.exe\n",
		"garbage\n",
		strings.Repeat("a", 64) + " *dist\\tool.exe\n",
		strings.Repeat("b", 64) + "  nested/tool.exe\n" + strings.Repeat("c", 64) + "  tool.exe\n",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, manifest string) {
		root := t.TempDir()
		p := filepath.Join(root, "SHA256SUMS")
		if err := os.WriteFile(p, []byte(manifest), 0o600); err != nil {
			t.Fatal(err)
		}
		_, _ = expectedHash(p, "tool.exe")
	})
}
