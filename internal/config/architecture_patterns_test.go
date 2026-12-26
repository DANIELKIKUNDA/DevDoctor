package config

import "testing"

func TestRecursiveArchitecturePatterns(t *testing.T) {
	for _, item := range []struct {
		pattern, path string
		match         bool
	}{
		{"src/**/domain/**", "src/new_module/domain/model.py", true},
		{"src/**/domain/**", "src/a/b/domain/private/model.py", true},
		{"src/**/domain/**", "src/domain/model.py", true},
		{"src/**/domain/**", "src/domain_extra/model.py", false},
		{"src/**/domain/**", "src/domain", false},
		{"**/read_model.py", "read_model.py", true},
		{"**/read_model.py", "src/new/module/read_model.py", true},
		{"src/*/domain/**", "src/a/b/domain/model.py", false},
		{"src/*/domain/**", "src/a/domain/model.py", true},
		{"src/**/ports/*.py", "src/a/application/ports/db.py", true},
		{"src/**/ports/*.py", "src/a/ports/nested/db.py", false},
		{"src/domain/**", "src/domain/model.py", true},
		{"src/domain/**", "src/domainish/model.py", false},
		{"src/domain/**", "src/domain", false},
		{"**", "main.py", true},
		{"**", "src/main.py", true},
	} {
		if got := MatchArchitecturePattern(item.path, item.pattern); got != item.match {
			t.Errorf("%q matches %q: %t; want %t", item.pattern, item.path, got, item.match)
		}
	}
	for _, p := range []string{"../src/**", "src/../domain/**", "/src/**", "C:/src/**", "src\\**", "src/**x/domain/**", "src/[/domain/**", "src//domain/**", "src/**/./domain/**"} {
		if ValidArchitecturePattern(p) || MatchArchitecturePattern("src/domain/model.py", p) {
			t.Errorf("unsafe/invalid pattern accepted: %q", p)
		}
	}
}

func TestCoverageScopePolicy(t *testing.T) {
	raw := "version: 1\nrequire_coverage: true\nrecursive_patterns: true\ncoverage_scope: [\"src/**\"]\ncoverage_exclude: [\"src/**/tests/**\"]\ngroups:\n  domain:\n    paths: [\"src/**/domain/**\"]\n"
	p, err := ParseArchitecturePolicy([]byte(raw))
	if err != nil || len(p.CoverageScope) != 1 || len(p.CoverageExclude) != 1 {
		t.Fatalf("bad policy %+v %v", p, err)
	}
	for _, bad := range []string{
		"version: 1\ncoverage_scope: [\"**\"]\n",
		"version: 1\ncoverage_exclude: [\"src/**\"]\n",
		"version: 1\nrecursive_patterns: true\ngroups:\n  domain:\n    paths: [\"src/**foo/**\"]\n",
		"version: 1\nrecursive_patterns: true\ngroups:\n  domain:\n    paths: [\"src/[/**\"]\n",
	} {
		if _, err := ParseArchitecturePolicy([]byte(bad)); err == nil {
			t.Errorf("accepted malformed config %s", bad)
		}
	}
}
