package config

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

type ArchitecturePolicy struct {
	Version int
	Groups  map[string]ArchitectureGroup
	Rules   map[string]ArchitectureRule
	Waivers map[string]ArchitectureWaiver
}
type ArchitectureGroup struct{ Paths []string }
type ArchitectureRule struct {
	Allow []string
	Deny  []string
}
type ArchitectureWaiver struct {
	From    string
	To      string
	Reason  string
	Expires string
}

func LoadArchitecturePolicy(path string) (ArchitecturePolicy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return ArchitecturePolicy{}, err
	}
	n, err := parseYAML(data)
	if err != nil {
		return ArchitecturePolicy{}, err
	}
	m, err := expectMap(n, "root")
	if err != nil {
		return ArchitecturePolicy{}, err
	}
	if err := rejectUnknown(m, "root", "version", "groups", "rules", "waivers"); err != nil {
		return ArchitecturePolicy{}, err
	}
	p := ArchitecturePolicy{Groups: map[string]ArchitectureGroup{}, Rules: map[string]ArchitectureRule{}, Waivers: map[string]ArchitectureWaiver{}}
	if x := m["version"]; x != nil {
		p.Version, err = expectInt(x, "version")
		if err != nil {
			return p, err
		}
	}
	if p.Version != 1 {
		return p, fmt.Errorf("architecture policy version must be 1")
	}
	if x := m["groups"]; x != nil {
		gm, e := expectMap(x, "groups")
		if e != nil {
			return p, e
		}
		for id, n := range gm {
			path := "groups." + id
			mm, e := expectMap(n, path)
			if e != nil {
				return p, e
			}
			if e = rejectUnknown(mm, path, "paths"); e != nil {
				return p, e
			}
			var g ArchitectureGroup
			if z := mm["paths"]; z != nil {
				g.Paths, e = expectStringSlice(z, path+".paths")
				if e != nil {
					return p, e
				}
			}
			if len(g.Paths) == 0 {
				return p, fmt.Errorf("%s.paths cannot be empty", path)
			}
			p.Groups[id] = g
		}
	}
	if x := m["rules"]; x != nil {
		rm, e := expectMap(x, "rules")
		if e != nil {
			return p, e
		}
		for id, n := range rm {
			path := "rules." + id
			mm, e := expectMap(n, path)
			if e != nil {
				return p, e
			}
			if e = rejectUnknown(mm, path, "allow", "deny"); e != nil {
				return p, e
			}
			var r ArchitectureRule
			if z := mm["allow"]; z != nil {
				r.Allow, e = expectStringSlice(z, path+".allow")
				if e != nil {
					return p, e
				}
			}
			if z := mm["deny"]; z != nil {
				r.Deny, e = expectStringSlice(z, path+".deny")
				if e != nil {
					return p, e
				}
			}
			p.Rules[id] = r
		}
	}
	if x := m["waivers"]; x != nil {
		wm, e := expectMap(x, "waivers")
		if e != nil {
			return p, e
		}
		for id, n := range wm {
			path := "waivers." + id
			mm, e := expectMap(n, path)
			if e != nil {
				return p, e
			}
			if e = rejectUnknown(mm, path, "from", "to", "reason", "expires"); e != nil {
				return p, e
			}
			var w ArchitectureWaiver
			for key, dst := range map[string]*string{"from": &w.From, "to": &w.To, "reason": &w.Reason, "expires": &w.Expires} {
				if z := mm[key]; z != nil {
					*dst, e = expectString(z, path+"."+key)
					if e != nil {
						return p, e
					}
				}
			}
			if strings.TrimSpace(w.Reason) == "" {
				return p, fmt.Errorf("%s.reason is required", path)
			}
			p.Waivers[id] = w
		}
	}
	for from, r := range p.Rules {
		if _, ok := p.Groups[from]; !ok {
			return p, fmt.Errorf("rule references unknown group %s", from)
		}
		for _, to := range append(append([]string{}, r.Allow...), r.Deny...) {
			if _, ok := p.Groups[to]; !ok {
				return p, fmt.Errorf("rule %s references unknown group %s", from, to)
			}
		}
	}
	ids := make([]string, 0, len(p.Groups))
	for id := range p.Groups {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	_ = ids
	return p, nil
}
