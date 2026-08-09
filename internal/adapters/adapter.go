package adapters

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/diagnostics"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/domain"
)

type Adapter interface {
	ID() string
	Detect(context.Context) Availability
	Parse(domain.CheckResult) ([]diagnostics.Diagnostic, error)
}

type Availability struct {
	Available bool   `json:"available"`
	Path      string `json:"path,omitempty"`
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
	parser      func([]byte, []byte, domain.CheckResult) ([]diagnostics.Diagnostic, error)
}

func (a baseAdapter) ID() string { return a.id }
func (a baseAdapter) Detect(ctx context.Context) Availability {
	_ = ctx
	for _, name := range a.executables {
		if p, err := exec.LookPath(name); err == nil {
			return Availability{Available: true, Path: p}
		}
	}
	return Availability{Available: false, Reason: "executable not found"}
}
func (a baseAdapter) Parse(r domain.CheckResult) ([]diagnostics.Diagnostic, error) {
	out, err := os.ReadFile(r.StdoutPath)
	if err != nil && r.StdoutPath != "" {
		return nil, fmt.Errorf("read stdout: %w", err)
	}
	errb, err := os.ReadFile(r.StderrPath)
	if err != nil && r.StderrPath != "" {
		return nil, fmt.Errorf("read stderr: %w", err)
	}
	if a.parser == nil {
		return nil, nil
	}
	ds, err := a.parser(out, errb, r)
	for i := range ds {
		ds[i].Provider = a.id
		ds[i].CheckID = r.CheckID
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
