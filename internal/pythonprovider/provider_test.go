package pythonprovider

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestResolveRejectsProjectAndRelativePATH(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "bin")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	real, err := exec.LookPath("python")
	if err != nil {
		t.Skip("Python required")
	}
	real, err = filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	name := "python"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	// Test a project-owned interpreter link; if links are prohibited by Windows
	// use a copy so the path check remains independently exercised.
	if err := os.Symlink(real, filepath.Join(dir, name)); err != nil {
		raw, e := os.ReadFile(real)
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(dir, name), raw, 0700); e != nil {
			t.Fatal(e)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+"."+string(os.PathListSeparator)+"bin")
	if got, e := Resolve(context.Background(), root); got != "" || !errors.Is(e, ErrUnavailable) {
		t.Fatalf("untrusted interpreter was selected: %q %v", got, e)
	}
}

func TestProbeBufferBounds(t *testing.T) {
	var b probeBuffer
	if _, e := b.Write(make([]byte, 4096)); e != nil {
		t.Fatal(e)
	}
	if _, e := b.Write([]byte("x")); e == nil {
		t.Fatal("expected cap")
	}
	if len(b.String()) != 4096 {
		t.Fatal("oversized output")
	}
}
