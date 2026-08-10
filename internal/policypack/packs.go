package policypack

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/platform/atomicfile"
)

type Pack struct {
	ID            string `json:"id"`
	Version       string `json:"version"`
	Name          string `json:"name"`
	Description   string `json:"description"`
	Architecture  string `json:"architecture,omitempty"`
	Certification string `json:"certification,omitempty"`
}

var builtins = map[string]Pack{
	"go-strict": {ID: "go-strict", Version: "1.0.0", Name: "Go Strict", Description: "Go domain boundaries plus test/vet certification", Architecture: `version: 1
groups:
  domain:
    paths: ["internal/domain/**"]
  infrastructure:
    paths: ["internal/platform/**", "internal/adapters/**"]
rules:
  domain:
    deny: ["infrastructure"]
waivers: {}
`, Certification: `version: 1
claims:
  go-tests:
    description: Go tests pass
    blocking: true
    requires: ["check:go-test"]
    allow_states: ["PROVEN"]
  go-vet:
    description: Go vet passes
    blocking: true
    requires: ["check:go-vet"]
    allow_states: ["PROVEN"]
`},
	"typescript-backend": {ID: "typescript-backend", Version: "1.0.0", Name: "TypeScript Backend", Description: "Clean boundaries and type/test/security certification", Architecture: `version: 1
groups:
  domain:
    paths: ["src/**/domain/**"]
  application:
    paths: ["src/**/application/**"]
  infrastructure:
    paths: ["src/**/infrastructure/**"]
  interfaces:
    paths: ["src/**/interfaces/**"]
rules:
  domain:
    deny: ["application", "infrastructure", "interfaces"]
  application:
    deny: ["interfaces"]
waivers: {}
`, Certification: `version: 1
claims:
  typecheck:
    description: TypeScript typecheck passes
    blocking: true
    requires: ["check:typecheck"]
    allow_states: ["PROVEN"]
  tests:
    description: Tests pass
    blocking: true
    requires: ["check:tests"]
    allow_states: ["PROVEN"]
`},
	"vue-frontend": {ID: "vue-frontend", Version: "1.0.0", Name: "Vue Frontend", Description: "Vue/TypeScript frontend baseline", Certification: `version: 1
claims:
  build:
    description: Frontend build passes
    blocking: true
    requires: ["check:build"]
    allow_states: ["PROVEN"]
  tests:
    description: Frontend tests pass
    blocking: true
    requires: ["check:tests"]
    allow_states: ["PROVEN"]
`},
	"release-hardened": {ID: "release-hardened", Version: "1.0.0", Name: "Release Hardened", Description: "Security and release evidence baseline", Certification: `version: 1
claims:
  tests:
    description: Test suite passes
    blocking: true
    requires: ["check:tests"]
    allow_states: ["PROVEN"]
  secrets:
    description: Secret scan passes
    blocking: true
    requires: ["check:gitleaks"]
    allow_states: ["PROVEN"]
  vulnerabilities:
    description: Vulnerability scan passes
    blocking: true
    requires: ["check:trivy"]
    allow_states: ["PROVEN"]
`},
}

func List() []Pack {
	ids := make([]string, 0, len(builtins))
	for id := range builtins {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]Pack, 0, len(ids))
	for _, id := range ids {
		out = append(out, builtins[id])
	}
	return out
}
func Get(id string) (Pack, bool) {
	p, ok := builtins[strings.ToLower(strings.TrimSpace(id))]
	return p, ok
}

type Manifest struct {
	SchemaVersion int               `json:"schema_version"`
	PackID        string            `json:"pack_id"`
	PackVersion   string            `json:"pack_version"`
	Files         map[string]string `json:"files_sha256"`
}

func Install(root, id string, overwrite bool) ([]string, error) {
	p, ok := Get(id)
	if !ok {
		return nil, fmt.Errorf("unknown policy pack %q", id)
	}
	dir := filepath.Join(root, ".devdoctor", "policies", p.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	files := []struct {
		name string
		data string
	}{
		{"architecture.yaml", p.Architecture},
		{"certification.yaml", p.Certification},
	}
	manifest := Manifest{SchemaVersion: 1, PackID: p.ID, PackVersion: p.Version, Files: map[string]string{}}
	var written []string
	for _, file := range files {
		if strings.TrimSpace(file.data) == "" {
			continue
		}
		path := filepath.Join(dir, file.name)
		if !overwrite {
			if _, err := os.Stat(path); err == nil {
				return written, errors.New("policy file already exists: " + path)
			}
		}
		data := []byte(file.data)
		if err := atomicfile.Write(path, data, 0o600); err != nil {
			return written, err
		}
		sum := sha256.Sum256(data)
		manifest.Files[file.name] = hex.EncodeToString(sum[:])
		written = append(written, path)
	}
	manifestPath := filepath.Join(dir, "pack.json")
	if !overwrite {
		if _, err := os.Stat(manifestPath); err == nil {
			return written, errors.New("policy file already exists: " + manifestPath)
		}
	}
	b, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return written, err
	}
	if err := atomicfile.Write(manifestPath, append(b, '\n'), 0o600); err != nil {
		return written, err
	}
	written = append(written, manifestPath)
	sort.Strings(written)
	return written, nil
}
