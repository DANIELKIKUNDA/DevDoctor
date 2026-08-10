package handoff

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/change"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/scheduler"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/security"
)

type Options struct {
	Root        string
	StateDir    string
	RunID       string
	Base        string
	Checks      map[string]config.CheckConfig
	Redactor    security.Redactor
	MaxLogBytes int64
}
type Manifest struct {
	SchemaVersion int         `json:"schema_version"`
	RunID         string      `json:"run_id"`
	CreatedAt     time.Time   `json:"created_at"`
	Files         []FileEntry `json:"files"`
	TotalBytes    int64       `json:"total_bytes"`
	TruncatedLogs bool        `json:"truncated_logs"`
}
type FileEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}
type Summary struct {
	RunID        string                        `json:"run_id"`
	Status       string                        `json:"status"`
	Checks       map[string]domain.CheckResult `json:"checks"`
	FailedChecks []string                      `json:"failed_checks"`
	FlakyChecks  []string                      `json:"flaky_checks"`
}
type Result struct {
	Directory string   `json:"directory"`
	ZipPath   string   `json:"zip_path"`
	Manifest  Manifest `json:"manifest"`
}

func Generate(ctx context.Context, o Options) (Result, error) {
	if o.MaxLogBytes <= 0 {
		o.MaxLogBytes = 512 * 1024
	}
	sink := scheduler.FileSink{StateDir: o.StateDir}
	state, err := sink.LoadRun(o.RunID)
	if err != nil {
		return Result{}, err
	}
	if state.RunID != o.RunID {
		return Result{}, errors.New("run identity mismatch")
	}
	dir := filepath.Join(o.StateDir, "handoff", o.RunID)
	if err := os.RemoveAll(dir); err != nil {
		return Result{}, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Result{}, err
	}
	summary := Summary{RunID: o.RunID, Checks: state.Checks, Status: runStatus(state.Checks)}
	ids := make([]string, 0, len(state.Checks))
	for id := range state.Checks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		r := state.Checks[id]
		if r.Status != domain.CheckPass && r.Status != domain.CheckSkipped {
			summary.FailedChecks = append(summary.FailedChecks, id)
		}
		if r.Flaky {
			summary.FlakyChecks = append(summary.FlakyChecks, id)
		}
	}
	if err := writeJSON(filepath.Join(dir, "summary.json"), summary, o.Redactor); err != nil {
		return Result{}, err
	}
	for _, name := range []string{"diagnostics.json", "evidence.json", "preflight.json", "report-agent.json"} {
		src := filepath.Join(o.StateDir, "runs", o.RunID, name)
		if _, e := os.Stat(src); e == nil {
			if e = copyRedacted(src, filepath.Join(dir, name), o.Redactor, -1); e != nil {
				return Result{}, e
			}
		}
	}
	ch, err := change.Analyze(ctx, o.Root, o.Base, nil)
	if err == nil {
		if err = writeJSON(filepath.Join(dir, "changed-files.json"), ch, o.Redactor); err != nil {
			return Result{}, err
		}
	} else {
		_ = atomicfile.Write(filepath.Join(dir, "change-analysis-warning.txt"), []byte(o.Redactor.RedactString(err.Error())+"\n"), 0o600)
	}
	if err := atomicfile.Write(filepath.Join(dir, "reproduction.md"), []byte(o.Redactor.RedactString(reproduction(o.Checks, summary))+"\n"), 0o600); err != nil {
		return Result{}, err
	}
	remaining := o.MaxLogBytes
	truncated := false
	runDir := filepath.Join(o.StateDir, "runs", o.RunID)
	for _, id := range ids {
		r := state.Checks[id]
		if r.Status == domain.CheckPass && !r.Flaky {
			continue
		}
		for label, path := range map[string]string{"stdout": r.StdoutPath, "stderr": r.StderrPath} {
			if path == "" || remaining <= 0 {
				continue
			}
			if !pathWithin(runDir, path) {
				return Result{}, fmt.Errorf("run artifact path escapes run directory: %s", label)
			}
			limit := int64(64 * 1024)
			if remaining < limit {
				limit = remaining
			}
			dst := filepath.Join(dir, "logs", id, label+".tail.txt")
			n, cut, e := copyTailRedacted(path, dst, o.Redactor, limit)
			if e != nil && !os.IsNotExist(e) {
				return Result{}, e
			}
			remaining -= n
			truncated = truncated || cut
		}
	}
	manifest, err := buildManifest(dir, o.RunID, truncated)
	if err != nil {
		return Result{}, err
	}
	if err = writeJSON(filepath.Join(dir, "manifest.json"), manifest, security.New()); err != nil {
		return Result{}, err
	}
	manifest, err = buildManifest(dir, o.RunID, truncated)
	if err != nil {
		return Result{}, err
	}
	if err = writeChecksums(dir, manifest.Files); err != nil {
		return Result{}, err
	}
	manifest, err = buildManifest(dir, o.RunID, truncated)
	if err != nil {
		return Result{}, err
	}
	zipPath := dir + ".zip"
	if err = zipDir(dir, zipPath); err != nil {
		return Result{}, err
	}
	return Result{Directory: dir, ZipPath: zipPath, Manifest: manifest}, nil
}
func runStatus(m map[string]domain.CheckResult) string {
	status := "pass"
	for _, r := range m {
		switch r.Status {
		case domain.CheckError, domain.CheckTimeout, domain.CheckCancelled:
			return "error"
		case domain.CheckFail:
			status = "fail"
		case domain.CheckBlocked:
			if status == "pass" {
				status = "blocked"
			}
		}
	}
	return status
}
func reproduction(checks map[string]config.CheckConfig, s Summary) string {
	var b strings.Builder
	b.WriteString("# DevDoctor agent handoff\n\nThis pack is deterministic and contains no generated diagnosis beyond recorded evidence.\n\n## Reproduce relevant checks\n\n")
	ids := append([]string(nil), s.FailedChecks...)
	ids = append(ids, s.FlakyChecks...)
	ids = unique(ids)
	if len(ids) == 0 {
		b.WriteString("No failing/flaky check in this run. Re-run `devdoctor run` to reproduce the certified path.\n")
		return b.String()
	}
	for _, id := range ids {
		c, ok := checks[id]
		if !ok {
			continue
		}
		fmt.Fprintf(&b, "- `%s`: `%s`", id, c.Command.Executable)
		for _, a := range c.Command.Args {
			fmt.Fprintf(&b, " %s", shellDisplay(a))
		}
		if c.Command.WorkingDir != "" {
			fmt.Fprintf(&b, " (working dir `%s`)", c.Command.WorkingDir)
		}
		b.WriteByte('\n')
	}
	return b.String()
}
func shellDisplay(v string) string {
	if v != "" && !strings.ContainsAny(v, " \t\"'`$&;|<>") {
		return v
	}
	return fmt.Sprintf("%q", v)
}
func writeJSON(path string, v any, r security.Redactor) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = r.RedactBytes(append(b, '\n'))
	return atomicfile.Write(path, b, 0o600)
}
func copyRedacted(src, dst string, r security.Redactor, limit int64) error {
	b, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if limit > 0 && int64(len(b)) > limit {
		b = b[len(b)-int(limit):]
	}
	return atomicfile.Write(dst, r.RedactBytes(b), 0o600)
}
func copyTailRedacted(src, dst string, r security.Redactor, limit int64) (int64, bool, error) {
	b, err := os.ReadFile(src)
	if err != nil {
		return 0, false, err
	}
	cut := int64(len(b)) > limit
	if cut {
		b = b[len(b)-int(limit):]
	}
	b = r.RedactBytes(b)
	if err := atomicfile.Write(dst, b, 0o600); err != nil {
		return 0, cut, err
	}
	return int64(len(b)), cut, nil
}
func buildManifest(dir, runID string, truncated bool) (Manifest, error) {
	m := Manifest{SchemaVersion: 1, RunID: runID, CreatedAt: time.Now().UTC(), TruncatedLogs: truncated}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		if rel == "manifest.json" || rel == "SHA256SUMS" {
			return nil
		}
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		sum := sha256.Sum256(b)
		m.Files = append(m.Files, FileEntry{Path: rel, SHA256: hex.EncodeToString(sum[:]), Bytes: int64(len(b))})
		m.TotalBytes += int64(len(b))
		return nil
	})
	sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Path < m.Files[j].Path })
	return m, err
}
func writeChecksums(dir string, files []FileEntry) error {
	var b strings.Builder
	for _, f := range files {
		fmt.Fprintf(&b, "%s  %s\n", f.SHA256, f.Path)
	}
	return atomicfile.Write(filepath.Join(dir, "SHA256SUMS"), []byte(b.String()), 0o600)
}
func zipDir(dir, dst string) error {
	tmp := dst + ".tmp"
	_ = os.Remove(tmp)
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(dir, path)
		rel = filepath.ToSlash(rel)
		h := &zip.FileHeader{Name: rel, Method: zip.Deflate}
		h.SetModTime(time.Unix(0, 0).UTC())
		w, e := zw.CreateHeader(h)
		if e != nil {
			return e
		}
		src, e := os.Open(path)
		if e != nil {
			return e
		}
		defer src.Close()
		_, e = io.Copy(w, src)
		return e
	})
	closeErr := zw.Close()
	fileErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = fileErr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}
func pathWithin(root, path string) bool {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	pathAbs, err := filepath.Abs(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, pathAbs)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

func unique(in []string) []string {
	m := map[string]bool{}
	for _, v := range in {
		m[v] = true
	}
	out := make([]string, 0, len(m))
	for v := range m {
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
