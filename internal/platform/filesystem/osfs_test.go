package filesystem

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteFileAtomicCreatesCompleteFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "nested", "state.json")
	fsys := New()
	payload := []byte(`{"ok":true}`)
	if err := fsys.WriteFileAtomic(path, payload, 0o600); err != nil {
		t.Fatalf("WriteFileAtomic() error = %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("content = %q, want %q", got, payload)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm()&0o077 != 0 {
		t.Fatalf("file mode = %o, expected no group/other permissions", info.Mode().Perm())
	}
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".devdoctor-tmp-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files leaked: %v", matches)
	}
}
