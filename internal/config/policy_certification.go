package config

import (
	"fmt"
	"os"
	"strings"
)

type CertificationPolicy struct {
	Version int
	Claims  map[string]ClaimPolicy
}

type ClaimPolicy struct {
	Description string
	Blocking    bool
	Requires    []string
	AllowStates []string
}

func LoadCertificationPolicy(path string) (CertificationPolicy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return CertificationPolicy{}, err
	}
	n, err := parseYAML(data)
	if err != nil {
		return CertificationPolicy{}, err
	}
	m, err := expectMap(n, "root")
	if err != nil {
		return CertificationPolicy{}, err
	}
	if err := rejectUnknown(m, "root", "version", "claims"); err != nil {
		return CertificationPolicy{}, err
	}
	out := CertificationPolicy{Claims: map[string]ClaimPolicy{}}
	if x := m["version"]; x != nil {
		out.Version, err = expectInt(x, "version")
		if err != nil {
			return out, err
		}
	}
	if out.Version != 1 {
		return out, fmt.Errorf("certification policy version must be 1")
	}
	if x := m["claims"]; x != nil {
		cm, e := expectMap(x, "claims")
		if e != nil {
			return out, e
		}
		for id, n := range cm {
			if !profileIDPattern.MatchString(id) {
				return out, fmt.Errorf("invalid certification claim id %q", id)
			}
			path := "claims." + id
			mm, e := expectMap(n, path)
			if e != nil {
				return out, e
			}
			if e = rejectUnknown(mm, path, "description", "blocking", "requires", "allow_states"); e != nil {
				return out, e
			}
			var c ClaimPolicy
			if z := mm["description"]; z != nil {
				c.Description, e = expectString(z, path+".description")
				if e != nil {
					return out, e
				}
			}
			if z := mm["blocking"]; z != nil {
				c.Blocking, e = expectBool(z, path+".blocking")
				if e != nil {
					return out, e
				}
			}
			if z := mm["requires"]; z != nil {
				c.Requires, e = expectStringSlice(z, path+".requires")
				if e != nil {
					return out, e
				}
			}
			if z := mm["allow_states"]; z != nil {
				c.AllowStates, e = expectStringSlice(z, path+".allow_states")
				if e != nil {
					return out, e
				}
			}
			if strings.TrimSpace(c.Description) == "" {
				return out, fmt.Errorf("%s.description is required", path)
			}
			if len(c.Requires) == 0 {
				return out, fmt.Errorf("%s.requires cannot be empty", path)
			}
			if len(c.AllowStates) == 0 {
				c.AllowStates = []string{"PROVEN"}
			}
			seenStates := map[string]bool{}
			for i, state := range c.AllowStates {
				state = strings.ToUpper(strings.TrimSpace(state))
				if !validEvidenceState(state) {
					return out, fmt.Errorf("%s.allow_states contains unsupported state %q", path, state)
				}
				if seenStates[state] {
					return out, fmt.Errorf("%s.allow_states contains duplicate state %q", path, state)
				}
				seenStates[state] = true
				c.AllowStates[i] = state
			}
			out.Claims[id] = c
		}
	}
	if len(out.Claims) == 0 {
		return out, fmt.Errorf("certification policy must define at least one claim")
	}
	return out, nil
}

func validEvidenceState(state string) bool {
	switch state {
	case "PROVEN", "FAILED", "UNPROVEN", "STALE", "BLOCKED", "HUMAN_REVIEW_REQUIRED", "NOT_APPLICABLE":
		return true
	default:
		return false
	}
}
