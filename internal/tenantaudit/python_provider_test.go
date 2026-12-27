package tenantaudit

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPythonProviderSkipsBothBrokenNamesBeforeRealRuntime(t *testing.T) {
	real, err := exec.LookPath("python")
	if err != nil {
		t.Skip("real Python 3 required")
	}
	out, err := exec.Command(real, "-I", "-S", "-c", "import ast,sys; print(sys.version_info.major)").Output()
	if err != nil || strings.TrimSpace(string(out)) != "3" {
		t.Skip("real Python 3 unavailable")
	}
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"python", "python3"} {
		if runtime.GOOS == "windows" {
			name += ".exe"
		}
		if err = os.WriteFile(filepath.Join(dir, name), raw, 0700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()
	result, err := scanPython(context.Background(), root, map[string][]byte{"src/query.py": []byte("q = 'SELECT id FROM students'\n")}, fixturePolicy().Tables)
	if err != nil || len(result) != 1 {
		t.Fatalf("later real interpreter not selected: %+v %v", result, err)
	}
}
