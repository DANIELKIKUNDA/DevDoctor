package studio

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
	"github.com/DANIELKIKUNDA/DevDoctor/internal/discovery"
)

type ToolAvailability struct {
	Name       string   `json:"name"`
	Available  bool     `json:"available"`
	RequiredBy []string `json:"required_by,omitempty"`
}
type QualityInventory struct {
	Technologies []string                   `json:"technologies"`
	Checks       []discovery.SuggestedCheck `json:"checks"`
	Unavailable  bool                       `json:"unavailable"`
	Tools        []ToolAvailability         `json:"tools"`
}

type QualityProposal struct {
	Checks      []string `json:"checks"`
	MaxParallel int      `json:"max_parallel"`
}

type QualityPreview struct {
	YAML     string   `json:"yaml"`
	SHA256   string   `json:"sha256"`
	Checks   int      `json:"checks"`
	Warnings []string `json:"warnings"`
}

// Expose known check names, fixed argument vectors and project-relative
// directories, never script bodies or arbitrary package metadata.
func discoverQuality(root string) QualityInventory {
	q := QualityInventory{Technologies: []string{}, Checks: []discovery.SuggestedCheck{}, Tools: inspectTools(nil)}
	report, err := discovery.Scan(root)
	if err != nil {
		q.Unavailable = true
		return q
	}
	for _, tech := range report.Technologies {
		q.Technologies = append(q.Technologies, tech.Name)
	}
	for _, check := range report.Suggested {
		// The discovery output is conservative, but paths and names still
		// originate in the candidate. Do not propose hidden or unsafe scopes.
		if check.WorkingDir != "" && check.WorkingDir != "." {
			if !safe(check.WorkingDir) || filepath.IsAbs(check.WorkingDir) {
				continue
			}
			hidden := false
			for _, dir := range strings.Split(check.WorkingDir, "/") {
				if skipDir(dir) {
					hidden = true
				}
			}
			if hidden {
				continue
			}
		}
		if len(check.ID) > 64 || len(q.Checks) >= 128 {
			q.Unavailable = true
			q.Checks = nil
			return q
		}
		q.Checks = append(q.Checks, check)
	}
	q.Tools = inspectTools(q.Checks)
	return q
}

// LookPath only inspects availability; never executes even --version and never
// searches arbitrary candidate-supplied executable paths. A match is not proof
// of the tool version, trustworthiness or installed project dependencies.
func inspectTools(checks []discovery.SuggestedCheck) []ToolAvailability {
	required := map[string][]string{
		"git":      {"Contrôle d’architecture"},
		"gitleaks": nil, "trivy": nil, "docker": nil, "psql": nil,
		"python": nil, "python3": nil, "py": nil, "node": nil, "npm": nil,
		"pnpm": nil, "yarn": nil, "go": nil,
	}
	for _, c := range checks {
		if _, known := required[c.Executable]; known {
			required[c.Executable] = append(required[c.Executable], c.ID)
		}
	}
	names := make([]string, 0, len(required))
	for name := range required {
		names = append(names, name)
	}
	sort.Strings(names)
	tools := make([]ToolAvailability, 0, len(names))
	for _, name := range names {
		_, err := exec.LookPath(name)
		tools = append(tools, ToolAvailability{Name: name, Available: err == nil, RequiredBy: required[name]})
	}
	return tools
}

func (s Snapshot) ProposeQuality(p QualityProposal) (QualityPreview, error) {
	if s.Quality.Unavailable {
		return QualityPreview{}, fmt.Errorf("inventaire des contrôles indisponible ou trop volumineux")
	}
	if p.MaxParallel != 1 && p.MaxParallel != 2 {
		return QualityPreview{}, fmt.Errorf("choisir un parallélisme de 1 ou 2")
	}
	if len(p.Checks) == 0 || len(p.Checks) > len(s.Quality.Checks) {
		return QualityPreview{}, fmt.Errorf("sélectionner au moins un contrôle proposé")
	}
	chosen := map[string]bool{}
	for _, id := range p.Checks {
		if chosen[id] {
			return QualityPreview{}, fmt.Errorf("contrôle sélectionné deux fois")
		}
		chosen[id] = true
	}
	r := discovery.Report{Root: s.root}
	for _, c := range s.Quality.Checks {
		if chosen[c.ID] {
			r.Suggested = append(r.Suggested, c)
			delete(chosen, c.ID)
		}
	}
	if len(chosen) != 0 {
		return QualityPreview{}, fmt.Errorf("contrôle inconnu : seuls les contrôles détectés sont proposés")
	}
	// Long or control-character directory names must not create invalid YAML.
	name := s.Project
	if len(name) > 128 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		name = "Projet DevDoctor"
	}
	// A stable identifier for this local project path, not a global identity.
	projectHash := sha256.Sum256([]byte(s.root))
	yaml := discovery.RenderConfigParallel(r, fmt.Sprintf("projet-%x", projectHash[:6]), name, p.MaxParallel)
	if _, err := config.Parse([]byte(yaml), s.root, "local"); err != nil {
		return QualityPreview{}, fmt.Errorf("la configuration proposée ne passe pas la validation DevDoctor")
	}
	sum := sha256.Sum256([]byte(yaml))
	return QualityPreview{YAML: yaml, SHA256: hex.EncodeToString(sum[:]), Checks: len(r.Suggested), Warnings: []string{
		"Proposition uniquement : aucun contrôle n’a été lancé, aucune dépendance installée, aucun fichier du projet modifié.",
		"Les scripts et tests d’un projet peuvent exécuter du code. Vérifier leurs commandes et dépendances dans une copie isolée avant tout lancement.",
		"Cette configuration locale ne remplace pas le gate indépendant : sécurité, règles métier, persistance réelle et CI exigent des preuves et une approbation distinctes.",
	}}, nil
}
