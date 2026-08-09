package adapters

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

type Adapter interface {
	ID() string
	Describe() Descriptor
	Detect(context.Context) Availability
	Parse(domain.CheckResult) ([]diagnostics.Diagnostic, error)
	Observe(domain.CheckResult) (map[string]string, error)
}

type Descriptor struct {
	ID                 string   `json:"id"`
	Executables        []string `json:"executables,omitempty"`
	VersionArgs        []string `json:"version_args,omitempty"`
	MachineFormats     []string `json:"machine_formats,omitempty"`
	Capabilities       []string `json:"capabilities,omitempty"`
	RecommendedTimeout string   `json:"recommended_timeout,omitempty"`
	RetrySafe          bool     `json:"retry_safe"`
	SensitiveData      []string `json:"sensitive_data,omitempty"`
}

type Availability struct {
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
	Version   string `json:"version,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

type Registry struct{ adapters map[string]Adapter }

func NewRegistry() *Registry {
	r := &Registry{adapters: map[string]Adapter{}}
	for _, a := range Builtins() {
		r.adapters[a.ID()] = a
	}
	return r
}
func (r *Registry) Get(id string) (Adapter, bool) {
	a, ok := r.adapters[strings.ToLower(strings.TrimSpace(id))]
	return a, ok
}
func (r *Registry) IDs() []string {
	out := make([]string, 0, len(r.adapters))
	for id := range r.adapters {
		out = append(out, id)
	}
	return out
}

type baseAdapter struct {
	id          string
	executables []string
	versionArgs []string
	descriptor  Descriptor
	parser      func([]byte, []byte, domain.CheckResult) ([]diagnostics.Diagnostic, error)
	observer    func([]byte, []byte, domain.CheckResult) map[string]string
}

func (a baseAdapter) ID() string { return a.id }
func (a baseAdapter) Describe() Descriptor {
	d := a.descriptor
	d.ID = a.id
	if len(d.Executables) == 0 {
		d.Executables = append([]string(nil), a.executables...)
	}
	if len(d.VersionArgs) == 0 {
		d.VersionArgs = append([]string(nil), a.versionArgs...)
	}
	return d
}
func (a baseAdapter) Detect(ctx context.Context) Availability {
	if len(a.executables) == 0 {
		return Availability{Available: true, Reason: "executable supplied by check configuration"}
	}
	for _, name := range a.executables {
		availability := DetectExecutable(ctx, name, a.versionArgs)
		if availability.Available {
			return availability
		}
	}
	return Availability{Available: false, Reason: "executable not found"}
}

// DetectExecutable resolves exactly the executable configured for a check and
// fingerprints its reported version without invoking a shell. This avoids
// certifying one binary while measuring a different provider installation.
func DetectExecutable(ctx context.Context, executable string, versionArgs []string) Availability {
	p, err := exec.LookPath(strings.TrimSpace(executable))
	if err != nil {
		return Availability{Available: false, Reason: "executable not found"}
	}
	availability := Availability{Available: true, Path: p}
	args := append([]string(nil), versionArgs...)
	if len(args) == 0 {
		args = []string{"--version"}
	}
	vctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	out, versionErr := exec.CommandContext(vctx, p, args...).CombinedOutput()
	cancel()
	if versionErr == nil {
		version := strings.TrimSpace(string(out))
		if len(version) > 300 {
			version = version[:300]
		}
		availability.Version = version
	}
	return availability
}

const maxParseArtifactBytes int64 = 64 << 20

func (a baseAdapter) Parse(r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	out, stdoutTruncated, err := readArtifactBounded(r.StdoutPath, maxParseArtifactBytes)
	if err != nil && r.StdoutPath != "" {
		return nil, fmt.Errorf("read stdout: %w", err)
	}
	errBytes, stderrTruncated, err := readArtifactBounded(r.StderrPath, maxParseArtifactBytes)
	if err != nil && r.StderrPath != "" {
		return nil, fmt.Errorf("read stderr: %w", err)
	}
	if a.parser == nil {
		return nil, nil
	}
	ds, err := a.parser(out, errBytes, r)
	truncated := stdoutTruncated || stderrTruncated
	for i := range ds {
		ds[i].Provider = a.id
		ds[i].CheckID = r.CheckID
		if truncated {
			ds[i].DiagnosticQuality = diagnostics.QualityPartial
		}
		if ds[i].RawArtifact == "" {
			if len(out) > 0 {
				ds[i].RawArtifact = r.StdoutPath
			} else {
				ds[i].RawArtifact = r.StderrPath
			}
		}
	}
	return diagnostics.Deduplicate(ds), err
}

func (a baseAdapter) Observe(r domain.CheckResult) (map[string]string, error) {
	if a.observer == nil {
		return nil, nil
	}
	out, _, err := readArtifactBounded(r.StdoutPath, maxParseArtifactBytes)
	if err != nil && r.StdoutPath != "" {
		return nil, fmt.Errorf("read stdout observations: %w", err)
	}
	errBytes, _, err := readArtifactBounded(r.StderrPath, maxParseArtifactBytes)
	if err != nil && r.StderrPath != "" {
		return nil, fmt.Errorf("read stderr observations: %w", err)
	}
	return a.observer(out, errBytes, r), nil
}

func readArtifactBounded(path string, limit int64) ([]byte, bool, error) {
	if strings.TrimSpace(path) == "" {
		return nil, false, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	if limit < 1 {
		return nil, false, fmt.Errorf("artifact read limit must be positive")
	}
	r := io.LimitReader(f, limit+1)
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, false, err
	}
	if int64(len(b)) > limit {
		return b[:limit], true, nil
	}
	return b, false, nil
}
