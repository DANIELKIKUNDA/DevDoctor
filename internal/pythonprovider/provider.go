// Package pythonprovider locates the trusted local Python 3 runtime for static audits.
package pythonprovider

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

var ErrUnavailable = errors.New("trusted Python 3 unavailable")

// Resolve shares one isolated probe and
// Windows preference for python.exe over python3.exe. It also tries later
// absolute PATH entries when a same-name alias masks a usable installation.
// A WindowsApps application execution alias is not a Python installation;
// do not launch it merely to discover that the Microsoft Store shim exists.
func Resolve(ctx context.Context, project string) (string, error) {
	root, err := filepath.Abs(project)
	if err != nil {
		return "", ErrUnavailable
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", ErrUnavailable
	}
	project = root
	projectInfo, err := os.Stat(root)
	if err != nil || !projectInfo.IsDir() {
		return "", ErrUnavailable
	}
	names := []string{"python3", "python"}
	if runtime.GOOS == "windows" {
		names = []string{"python.exe", "python3.exe"}
	}
	seen := map[string]bool{}
	attempts := 0
	for _, name := range names {
		for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
			if ctx.Err() != nil || attempts >= 32 {
				return "", ErrUnavailable
			}
			// Never search a relative PATH entry or the candidate's current
			// directory. Real Python is a regular executable outside project.
			if !filepath.IsAbs(dir) {
				continue
			}
			p := filepath.Join(dir, name)
			if candidateInterpreter(project, projectInfo, p) || windowsAppAlias(p) {
				continue
			}
			p, e := filepath.EvalSymlinks(p)
			if e != nil || candidateInterpreter(project, projectInfo, p) || windowsAppAlias(p) {
				continue
			}
			info, e := os.Stat(p)
			if e != nil || !info.Mode().IsRegular() || (runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0) {
				continue
			}
			key := p
			if runtime.GOOS == "windows" {
				key = strings.ToLower(key)
			}
			if seen[key] {
				continue
			}
			seen[key] = true
			attempts++
			probe, cancel := context.WithTimeout(ctx, 5*time.Second)
			cmd := exec.CommandContext(probe, p, "-I", "-S", "-c", "import ast,sys; print('devdoctor-python3' if sys.version_info.major==3 else 'unsupported')")
			cmd.Dir = filepath.Dir(p)
			var out probeBuffer
			cmd.Stdout = &out
			err := cmd.Run()
			cancel()
			if err == nil && strings.TrimSpace(out.String()) == "devdoctor-python3" {
				return p, nil
			}
		}
	}
	return "", ErrUnavailable
}

func candidateInterpreter(root string, rootInfo os.FileInfo, file string) bool {
	rel, e := filepath.Rel(root, file)
	if e == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return true
	}
	// Inspect the ancestors before resolving the executable itself. A lexical
	// PATH may use macOS /var, an alternate Windows path, or an explicit
	// symlink to the project directory. Resolving the final executable alone
	// loses that ancestry when the candidate is itself a link pointing out.
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		info, err := os.Stat(dir)
		if err == nil && os.SameFile(rootInfo, info) {
			return true
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	return false
}

func windowsAppAlias(file string) bool {
	return runtime.GOOS == "windows" && strings.EqualFold(filepath.Base(filepath.Dir(file)), "WindowsApps")
}

type probeBuffer struct{ buf bytes.Buffer }

func (w *probeBuffer) String() string { return w.buf.String() }

func (w *probeBuffer) Write(p []byte) (int, error) {
	if w.buf.Len()+len(p) > 4096 {
		return 0, errors.New("Python probe output exceeded limit")
	}
	return w.buf.Write(p)
}
