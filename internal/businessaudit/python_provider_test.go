package businessaudit

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Reproduce an unusable python3 alias before a real Python on PATH. On
// Windows the fake is an actual executable, not a .cmd file or store app.
// A copy of the Go test executable rejects Python's flags and exits nonzero.
// No Microsoft Store alias is started, and the user's real PATH is restored.
func TestPythonProviderSkipsUnusablePython3Alias(t *testing.T) {
	python, err := exec.LookPath("python")
	if err != nil {
		t.Skip("real python executable on PATH required")
	}
	real, err := filepath.Abs(python)
	if err != nil {
		t.Fatal(err)
	}
	real, err = filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	check := exec.Command(real, "-I", "-S", "-c", "import ast,sys; print('devdoctor-python3' if sys.version_info.major==3 else 'unsupported')")
	out, err := check.Output()
	if err != nil || strings.TrimSpace(string(out)) != "devdoctor-python3" {
		t.Skip("real Python 3 executable unavailable")
	}

	aliasDir := filepath.Join(t.TempDir(), "WindowsApps")
	if err = os.Mkdir(aliasDir, 0700); err != nil {
		t.Fatal(err)
	}
	name := "python3"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(aliasDir, name), raw, 0700); err != nil {
		t.Fatal(err)
	}

	// Keep the original trusted runtime PATH after the intentionally bad
	// alias; both python3 and python can be present as in Daniel's report.
	t.Setenv("PATH", aliasDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	root := t.TempDir()
	put(t, root, "src/application/pricing.py", "amount = price * tax\n")
	r, err := Scan(root)
	if err != nil || r.FilesAST != 1 || r.FilesUnavailable != 0 || len(r.Findings) != 1 || r.Findings[0].Code != "BUSINESS_MONEY_CALCULATION" {
		t.Fatalf("valid Python source lost behind alias: %+v %v", r, err)
	}
}

func TestPythonProviderSkipsBothBrokenNamesBeforeRealRuntime(t *testing.T) {
	real, err := exec.LookPath("python")
	if err != nil {
		t.Skip("real Python 3 required")
	}
	cmd := exec.Command(real, "-I", "-S", "-c", "import ast,sys; print(sys.version_info.major)")
	out, err := cmd.Output()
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
	put(t, root, "src/application/pricing.py", "amount = price * tax\n")
	r, err := Scan(root)
	if err != nil || r.FilesAST != 1 || r.FilesUnavailable != 0 || len(r.Findings) != 1 {
		t.Fatalf("later real interpreter not selected: %+v %v", r, err)
	}
}
