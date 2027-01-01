package studio

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// A stack is suggested only when the sibling roles tell a consistent story.
// No global inference from a single folder called "services" or "models".
type profileRoot struct {
	Path     string   `json:"path"`
	Models   []string `json:"models"`
	Evidence string   `json:"evidence,omitempty"`
}

var clientRoles = []string{"view", "vm", "model", "controller", "page", "component", "hook", "service"}
var clientPresets = map[string][]string{
	"mvvm":       {"view", "vm", "model", "service"},
	"mvc":        {"view", "controller", "model", "service"},
	"composants": {"page", "component", "hook", "service"},
}

func profileRole(base string) string {
	switch strings.ToLower(strings.NewReplacer("-", "", "_", "").Replace(base)) {
	case "views", "view", "vues":
		return "view"
	case "viewmodel", "viewmodels", "vm":
		return "vm"
	case "model", "models", "modeles":
		return "model"
	case "controller", "controllers", "controleurs":
		return "controller"
	case "pages", "screens":
		return "page"
	case "components", "composants":
		return "component"
	case "hooks", "composables":
		return "hook"
	case "services", "service", "data":
		return "service"
	}
	return ""
}

func (s *Snapshot) suggestProfiles(hints map[string]string) {
	byParent := map[string][]int{}
	for i, d := range s.Directories {
		key := filepath.ToSlash(filepath.Dir(d.Path))
		byParent[key] = append(byParent[key], i)
	}
	kinds := map[string]bool{}
	for parent, indices := range byParent {
		hint := nearestHint(parent, hints)
		have := map[string]bool{}
		for _, i := range indices {
			d := s.Directories[i]
			have[roleWithHint(d.Path, hint)] = true
			have[d.Suggested] = true
		}
		var choices []string
		if have["domain"] && have["application"] && have["infrastructure"] {
			choices = append(choices, "ddd-clean")
		}
		if have["view"] && have["model"] {
			if have["vm"] {
				choices = append(choices, "mvvm")
			}
			if have["controller"] {
				choices = append(choices, "mvc")
			}
		}
		if have["component"] && (have["page"] || have["hook"]) {
			choices = append(choices, "composants")
		}
		if len(choices) == 0 {
			continue
		}
		s.Profiles = append(s.Profiles, profileRoot{parent, choices, hint})
		if len(choices) > 1 {
			s.Ambiguous = true
			for _, i := range indices {
				s.Directories[i].Suggested = ""
			}
			continue
		}
		kinds[choices[0]] = true
		if roles := clientPresets[choices[0]]; roles != nil {
			for _, i := range indices {
				d := &s.Directories[i]
				role := roleWithHint(d.Path, hint)
				d.Suggested = ""
				if contains(roles, role) {
					d.Suggested = role
				}
			}
		}
	}
	sort.Slice(s.Profiles, func(i, j int) bool { return s.Profiles[i].Path < s.Profiles[j].Path })
	if !s.Ambiguous {
		for k := range kinds {
			s.SuggestedPreset = k
		}
		if len(kinds) > 1 {
			s.SuggestedPreset = "mixed"
		}
	}
	// A directory such as api/ can be a project root rather than an interface.
	for i := range s.Directories {
		d := &s.Directories[i]
		for _, r := range s.Profiles {
			if d.Path == r.Path || under(r.Path, d.Path) {
				d.Suggested = ""
				break
			}
		}
		if s.SuggestedPreset != "" && !contains(allowedRoles(s.SuggestedPreset), d.Suggested) {
			d.Suggested = ""
		}
	}
}

func allowedRoles(preset string) []string {
	if preset == "mixed" {
		return append(append([]string{}, layers...), clientRoles...)
	}
	if roles := clientPresets[preset]; roles != nil {
		return roles
	}
	return layers
}

func requiredRoles(p Proposal) ([]string, error) {
	switch p.Preset {
	case "ddd-clean", "hexagonal", "cqrs":
		return layers[:3], nil
	case "mvc", "mvvm":
		return clientPresets[p.Preset][:3], nil
	case "composants":
		if len(p.Groups["page"])+len(p.Groups["hook"]) == 0 {
			return nil, fmt.Errorf("sélectionner une page ou un hook")
		}
		return []string{"component"}, nil
	case "mixed":
		var required []string
		count := 0
		if len(p.Groups["domain"])+len(p.Groups["application"])+len(p.Groups["infrastructure"])+len(p.Groups["interfaces"]) > 0 {
			required = append(required, layers[:3]...)
			count++
		}
		for _, role := range []string{"vm", "controller"} {
			if len(p.Groups[role]) > 0 {
				required = append(required, "view", "model", role)
				count++
			}
		}
		if len(p.Groups["component"]) > 0 {
			if len(p.Groups["page"])+len(p.Groups["hook"]) == 0 {
				return nil, fmt.Errorf("sélectionner une page ou un hook")
			}
			count++
		}
		if count < 2 {
			return nil, fmt.Errorf("choisir au moins deux profils complets")
		}
		return required, nil
	}
	return nil, fmt.Errorf("choisir un modèle proposé")
}

func writeClientRules(b *strings.Builder, p Proposal, py bool) {
	for _, role := range clientRoles {
		if len(p.Groups[role]) == 0 {
			continue
		}
		var deny []string
		for _, target := range map[string][]string{
			"view":      {"service", "infrastructure"},
			"vm":        {"view"},
			"model":     {"view", "controller", "vm", "component", "page"},
			"component": {"page", "service", "infrastructure"},
			"hook":      {"page", "component"},
			"service":   {"view", "vm", "controller", "component", "page", "hook"},
		}[role] {
			if len(p.Groups[target]) > 0 {
				deny = append(deny, target)
			}
		}
		presentation := role == "view" || role == "component"
		if len(deny) == 0 && !p.TypeScriptAST && !presentation && !p.StrictPaths && !p.Cycles {
			continue
		}
		fmt.Fprintf(b, "  %s:\n", role)
		if len(deny) > 0 {
			fmt.Fprintf(b, "    deny: %s\n", yamlList(deny))
			if p.StrictPaths {
				fmt.Fprintf(b, "    deny_reachable: %s\n", yamlList(deny))
			}
		}
		if p.TypeScriptAST || p.StrictPaths || p.Cycles {
			b.WriteString("    deny_cycles: true\n")
		}
		if presentation {
			if py {
				b.WriteString("    deny_python_sql: true\n")
			}
			if p.TypeScriptAST {
				b.WriteString("    deny_typescript_http: true\n")
			}
			b.WriteString("    deny_imports: [\"axios\", \"node-fetch\", \"undici\", \"node:http\", \"node:https\"]\n")
		}
	}
}
