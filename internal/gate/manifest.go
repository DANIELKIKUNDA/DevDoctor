// Package gate composes fresh DevDoctor checks under a separately trusted
// manifest. It never treats an unavailable or skipped required check as pass.
package gate

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/persistence"
)

type Manifest struct {
	Version                  int                   `json:"version"`
	BaseCommit               string                `json:"base_commit"`
	ArchitecturePolicy       string                `json:"architecture_policy"`
	ArchitectureSHA256       string                `json:"architecture_sha256"`
	Checks                   []Check               `json:"checks"`
	Persistence              *persistence.Contract `json:"persistence,omitempty"`
	TrustedInputs            []PinnedInput         `json:"trusted_inputs,omitempty"`
	PersistenceNotApplicable string                `json:"persistence_not_applicable,omitempty"`
}
type PinnedInput struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}
type Check struct {
	ID             string   `json:"id"`
	Category       string   `json:"category"`
	Adapter        string   `json:"adapter"`
	Argv           []string `json:"argv"`
	TimeoutSeconds int      `json:"timeout_seconds"`
}
type Plan struct {
	Inputs         []PinnedInput
	Manifest       Manifest
	ManifestSHA256 string
	Policy         []byte
	Root           string
}

var shaRE = regexp.MustCompile(`^[0-9a-f]{64}$`)
var commitRE = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)
var idRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func outside(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	return err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
func pinnedFile(path, digest string, limit int64) ([]byte, error) {
	if !shaRE.MatchString(digest) {
		return nil, fmt.Errorf("invalid SHA-256 pin")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("pinned file is not regular or exceeds limit")
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) > limit {
		return nil, fmt.Errorf("pinned file read failed")
	}
	sum := sha256.Sum256(data)
	if hex.EncodeToString(sum[:]) != digest {
		return nil, fmt.Errorf("SHA-256 pin mismatch")
	}
	return data, nil
}
func realAbs(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func Load(root, manifestPath, digest string) (Plan, error) {
	var plan Plan
	root, err := realAbs(root)
	if err != nil {
		return plan, err
	}
	path, err := realAbs(manifestPath)
	if err != nil {
		return plan, err
	}
	if !outside(root, path) {
		return plan, fmt.Errorf("trusted manifest must be outside the audited checkout")
	}
	data, err := pinnedFile(path, digest, 1<<20)
	if err != nil {
		return plan, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m Manifest
	if err = dec.Decode(&m); err != nil {
		return plan, fmt.Errorf("invalid manifest: %w", err)
	}
	var extra any
	if err = dec.Decode(&extra); err != io.EOF {
		return plan, fmt.Errorf("unexpected trailing manifest content")
	}
	if err = m.validate(); err != nil {
		return plan, err
	}
	if filepath.IsAbs(m.ArchitecturePolicy) || filepath.VolumeName(m.ArchitecturePolicy) != "" || strings.ContainsAny(m.ArchitecturePolicy, "\\:") {
		return plan, fmt.Errorf("architecture_policy must be relative to trusted manifest")
	}
	dir := filepath.Dir(path)
	policyPath, err := realAbs(filepath.Join(dir, filepath.FromSlash(m.ArchitecturePolicy)))
	if err != nil {
		return plan, err
	}
	if outside(dir, policyPath) || !outside(root, policyPath) {
		return plan, fmt.Errorf("architecture policy escapes trusted manifest directory or enters checkout")
	}
	policy, err := pinnedFile(policyPath, m.ArchitectureSHA256, 1<<20)
	if err != nil {
		return plan, err
	}
	p, err := config.ParseArchitecturePolicy(policy)
	if err != nil || !p.RequireCoverage {
		return plan, fmt.Errorf("gate requires a valid architecture policy with strict coverage")
	}
	inputs := []PinnedInput{{Path: path, SHA256: digest}, {Path: policyPath, SHA256: m.ArchitectureSHA256}}
	if len(m.TrustedInputs) > 32 {
		return plan, fmt.Errorf("too many trusted inputs")
	}
	for _, input := range m.TrustedInputs {
		if input.Path == "" || filepath.IsAbs(input.Path) || filepath.VolumeName(input.Path) != "" || strings.ContainsAny(input.Path, "\\:") {
			return plan, fmt.Errorf("trusted input must be manifest-relative")
		}
		inputPath, err := realAbs(filepath.Join(dir, filepath.FromSlash(input.Path)))
		if err != nil || outside(dir, inputPath) || !outside(root, inputPath) {
			return plan, fmt.Errorf("trusted input escapes manifest directory or enters checkout")
		}
		if _, err = pinnedFile(inputPath, input.SHA256, 1<<20); err != nil {
			return plan, fmt.Errorf("trusted input pin mismatch")
		}
		inputs = append(inputs, PinnedInput{Path: inputPath, SHA256: input.SHA256})
	}
	return Plan{Manifest: m, ManifestSHA256: digest, Policy: policy, Root: root, Inputs: inputs}, nil
}
func (m *Manifest) validate() error {
	if m.Version != 1 || !commitRE.MatchString(m.BaseCommit) || m.ArchitecturePolicy == "" || !shaRE.MatchString(m.ArchitectureSHA256) {
		return fmt.Errorf("invalid version, base commit or architecture pin")
	}
	if len(m.Checks) == 0 || len(m.Checks) > 24 {
		return fmt.Errorf("require 1..24 checks")
	}
	seen := map[string]bool{"architecture": true, "architecture-final": true, "supply-chain": true, "persistence": true, "workspace": true}
	counts := map[string]int{}
	for i := range m.Checks {
		c := &m.Checks[i]
		if !idRE.MatchString(c.ID) || seen[c.ID] {
			return fmt.Errorf("invalid or duplicate check id")
		}
		seen[c.ID] = true
		allowed := false
		switch c.Category {
		case "security":
			allowed = c.Adapter == "generic" || c.Adapter == "semgrep" || c.Adapter == "gitleaks" || c.Adapter == "trivy"
		case "quality":
			allowed = c.Adapter == "generic" || c.Adapter == "typescript" || c.Adapter == "eslint" || c.Adapter == "vitest" || c.Adapter == "jest" || c.Adapter == "test" || c.Adapter == "playwright"
		}
		if !allowed {
			return fmt.Errorf("unsupported check category or adapter")
		}
		counts[c.Category]++
		if len(c.Argv) == 0 || len(c.Argv) > 64 || strings.TrimSpace(c.Argv[0]) == "" {
			return fmt.Errorf("required check must have direct argv")
		}
		for _, arg := range c.Argv {
			if strings.ContainsRune(arg, 0) || len(arg) > 4096 {
				return fmt.Errorf("invalid command argument")
			}
		}
		if c.TimeoutSeconds < 1 || c.TimeoutSeconds > 1800 {
			return fmt.Errorf("timeout_seconds must be 1..1800")
		}
	}
	if counts["security"] == 0 || counts["quality"] == 0 {
		return fmt.Errorf("at least one security and one quality check required")
	}
	if (m.Persistence == nil) == (strings.TrimSpace(m.PersistenceNotApplicable) == "") {
		return fmt.Errorf("choose a persistence contract or explicit not-applicable reason")
	}
	if len(m.PersistenceNotApplicable) > 300 {
		return fmt.Errorf("persistence reason too long")
	}
	if m.Persistence != nil {
		if err := m.Persistence.Validate(); err != nil {
			return err
		}
	}
	return nil
}
