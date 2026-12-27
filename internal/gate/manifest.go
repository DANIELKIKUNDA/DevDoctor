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
	Version                  int                         `json:"version"`
	BaseCommit               string                      `json:"base_commit"`
	ArchitecturePolicy       string                      `json:"architecture_policy"`
	ArchitectureSHA256       string                      `json:"architecture_sha256"`
	Checks                   []Check                     `json:"checks"`
	Persistence              *persistence.Contract       `json:"persistence,omitempty"`
	SQLitePersistence        *persistence.SQLiteContract `json:"sqlite_persistence,omitempty"`
	TrustedInputs            []PinnedInput               `json:"trusted_inputs,omitempty"`
	PersistenceNotApplicable string                      `json:"persistence_not_applicable,omitempty"`
	NotApplicable            map[string]string           `json:"not_applicable,omitempty"`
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
	QuickPaths     []string `json:"quick_paths,omitempty"`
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
	if m.Version == 2 {
		isPinned := func(arg string) bool {
			if !filepath.IsAbs(arg) {
				return false
			}
			actual, e := realAbs(arg)
			if e != nil || actual != filepath.Clean(arg) || !outside(root, actual) {
				return false
			}
			for _, input := range inputs[2:] {
				if input.Path == actual {
					return true
				}
			}
			return false
		}
		for _, check := range m.Checks {
			if check.Category == "security" && check.Adapter == "gitleaks" {
				for _, flag := range []string{"--config", "--gitleaks-ignore-path"} {
					val, ok := uniqueArgValue(check.Argv, flag)
					if !ok || !isPinned(val) {
						return plan, fmt.Errorf("Gitleaks requires independently pinned config and ignore files")
					}
				}
			}
			if check.Category == "dependencies" {
				// Trivy defaults would let a candidate provide .trivyignore
				// or trivy.yaml and suppress results. Require owner files.
				for _, flag := range []string{"--config", "--ignorefile"} {
					val, ok := uniqueArgValue(check.Argv, flag)
					if !ok || !isPinned(val) {
						return plan, fmt.Errorf("dependency scanner requires independently pinned config and ignore files")
					}
				}
			}
			if check.Category != "business" && check.Category != "migrations" {
				continue
			}
			exe, e := realAbs(check.Argv[0])
			if e != nil || !outside(root, exe) {
				return plan, fmt.Errorf("acceptance executable must be outside checkout")
			}
			// Require the exact canonical file in argv[1] to have a separately
			// approved digest. A candidate script or an unpinned wrapper cannot
			// substitute for this independent acceptance harness.
			if !isPinned(check.Argv[1]) {
				return plan, fmt.Errorf("acceptance script must be independently pinned in trusted_inputs")
			}
		}
	}
	return Plan{Manifest: m, ManifestSHA256: digest, Policy: policy, Root: root, Inputs: inputs}, nil
}
func (m *Manifest) validate() error {
	if (m.Version != 1 && m.Version != 2) || !commitRE.MatchString(m.BaseCommit) || m.ArchitecturePolicy == "" || !shaRE.MatchString(m.ArchitectureSHA256) {
		return fmt.Errorf("invalid version, base commit or architecture pin")
	}
	if len(m.Checks) == 0 || len(m.Checks) > 24 {
		return fmt.Errorf("require 1..24 checks")
	}
	seen := map[string]bool{"architecture": true, "architecture-final": true, "supply-chain": true, "persistence": true, "workspace": true}
	if m.Version == 2 {
		seen["dependencies"] = true
		seen["migrations"] = true
	}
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
			allowed = (m.Version == 1 && c.Adapter == "generic") || c.Adapter == "semgrep" || c.Adapter == "gitleaks" || c.Adapter == "trivy"
		case "dependencies":
			allowed = m.Version == 2 && c.Adapter == "trivy"
		case "migrations", "business":
			allowed = m.Version == 2 && c.Adapter == "generic"
		case "quality":
			allowed = c.Adapter == "generic" || c.Adapter == "typescript" || c.Adapter == "eslint" || c.Adapter == "vitest" || c.Adapter == "jest" || c.Adapter == "test" || c.Adapter == "playwright"
		}
		if !allowed {
			return fmt.Errorf("unsupported check category or adapter")
		}
		counts[c.Category]++
		if len(c.QuickPaths) > 64 {
			return fmt.Errorf("too many approved quick paths")
		}
		for _, path := range c.QuickPaths {
			if !quickPatternValid(path) {
				return fmt.Errorf("invalid approved quick path")
			}
		}
		if len(c.Argv) == 0 || len(c.Argv) > 64 || strings.TrimSpace(c.Argv[0]) == "" {
			return fmt.Errorf("required check must have direct argv")
		}
		for _, arg := range c.Argv {
			if strings.ContainsRune(arg, 0) || len(arg) > 4096 {
				return fmt.Errorf("invalid command argument")
			}
		}
		if m.Version == 2 && c.Category == "dependencies" && !vulnerabilityArgs(c.Argv) {
			return fmt.Errorf("dependency check requires Trivy filesystem JSON vulnerability scan with package inventory")
		}
		if m.Version == 2 && (c.Category == "business" || c.Category == "migrations") &&
			(len(c.Argv) < 2 || !filepath.IsAbs(c.Argv[0]) || !filepath.IsAbs(c.Argv[1])) {
			return fmt.Errorf("acceptance checks require absolute executable and approved external script as first argument")
		}
		if c.TimeoutSeconds < 1 || c.TimeoutSeconds > 1800 {
			return fmt.Errorf("timeout_seconds must be 1..1800")
		}
	}
	if counts["security"] == 0 || counts["quality"] == 0 {
		return fmt.Errorf("at least one security and one quality check required")
	}
	if m.Version == 1 && len(m.NotApplicable) != 0 {
		return fmt.Errorf("not_applicable requires manifest version 2")
	}
	if m.Version == 2 {
		if counts["business"] == 0 {
			return fmt.Errorf("at least one independent business acceptance check required")
		}
		for category, reason := range m.NotApplicable {
			if (category != "dependencies" && category != "migrations") || strings.TrimSpace(reason) == "" || len(reason) > 300 {
				return fmt.Errorf("invalid not-applicable category or reason")
			}
		}
		for _, category := range []string{"dependencies", "migrations"} {
			_, omitted := m.NotApplicable[category]
			if (counts[category] == 0) != omitted {
				return fmt.Errorf("%s: choose checks or explicit not-applicable reason", category)
			}
		}
	}
	countPersistence := 0
	if m.Persistence != nil {
		countPersistence++
	}
	if m.SQLitePersistence != nil {
		if m.Version != 2 {
			return fmt.Errorf("SQLite persistence requires manifest version 2")
		}
		if err := m.SQLitePersistence.Validate(); err != nil {
			return err
		}
		countPersistence++
	}
	if strings.TrimSpace(m.PersistenceNotApplicable) != "" {
		countPersistence++
	}
	if countPersistence != 1 {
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

// Require explicit flags, not merely a generic command emitting arbitrary JSON.
// The owner still reviews the exact scope, exclusions and scanner version.
func vulnerabilityArgs(argv []string) bool {
	if len(argv) < 2 || (argv[1] != "fs" && argv[1] != "filesystem") {
		return false
	}
	flags := map[string]string{}
	for i := 2; i < len(argv); i++ {
		k, v, eq := strings.Cut(argv[i], "=")
		if k != "--scanners" && k != "--format" && k != "--list-all-pkgs" {
			continue
		}
		if _, exists := flags[k]; exists {
			return false
		}
		if !eq {
			if k == "--list-all-pkgs" {
				v = "true"
			} else {
				i++
				if i >= len(argv) {
					return false
				}
				v = argv[i]
			}
		}
		flags[k] = v
	}
	return flags["--scanners"] == "vuln" && flags["--format"] == "json" && flags["--list-all-pkgs"] == "true" && argv[len(argv)-1] == "."
}

func uniqueArgValue(argv []string, name string) (string, bool) {
	value := ""
	for i := 1; i < len(argv); i++ {
		k, v, eq := strings.Cut(argv[i], "=")
		if k != name {
			continue
		}
		if value != "" {
			return "", false
		}
		if !eq {
			i++
			if i >= len(argv) {
				return "", false
			}
			v = argv[i]
		}
		if v == "" {
			return "", false
		}
		value = v
	}
	return value, value != ""
}
