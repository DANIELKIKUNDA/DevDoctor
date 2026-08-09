package security

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactorRemovesKnownAndCommonSecrets(t *testing.T) {
	r := New("super-secret-value")
	input := strings.Join([]string{
		"known=super-secret-value",
		"Authorization: Bearer abcdefghijklmnopqrstuvwxyz.123",
		"token=topsecret123",
		`{"password":"hunter2","ok":true}`,
		"https://daniel:privatepass@example.test/api",
		"ghp_abcdefghijklmnopqrstuvwxyz1234567890",
	}, "\n")
	out := r.RedactString(input)
	for _, secret := range []string{"super-secret-value", "abcdefghijklmnopqrstuvwxyz.123", "topsecret123", "hunter2", "privatepass", "ghp_abcdefghijklmnopqrstuvwxyz1234567890"} {
		if strings.Contains(out, secret) {
			t.Fatalf("secret %q survived redaction: %s", secret, out)
		}
	}
	if !strings.Contains(out, replacement) {
		t.Fatalf("expected replacement marker: %s", out)
	}
}

func TestRedactFileKeepsArtifactAndPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "stdout.log")
	if err := os.WriteFile(path, []byte("first\nPASSWORD=secret-value\nlast\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := New("secret-value").RedactFile(path); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "secret-value") || !strings.Contains(string(b), replacement) {
		t.Fatalf("unexpected redacted file: %s", b)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("artifact too permissive: %o", info.Mode().Perm())
	}
}
