package architecture

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

// An order and its lines usually know each other: refused only on request.
func TestNeighbourLoops(t *testing.T) {
	body := func(ext, self, other string) string {
		switch ext {
		case "java":
			return "package app.domain;\npublic class " + self + " { " + other + " link; }\n"
		case "cs":
			return "namespace App.Domain;\npublic class " + self + " { public " + other + " Link; }\n"
		}
		return "<?php\nnamespace App\\Domain;\nclass " + self + " { public " + other + " $link; }\n"
	}
	for _, ext := range []string{"java", "cs", "php"} {
		if ext != "java" && !nsEnabled() {
			continue
		}
		for _, loop := range []bool{true, false} {
			root, folder := t.TempDir(), "app/domain"
			if ext == "java" {
				folder = "src/main/java/app/domain"
				java, err := exec.LookPath("java")
				if err != nil {
					continue
				}
				t.Setenv("DEVDOCTOR_JAVA21", java)
			}
			back := "Order"
			if !loop {
				back = "Product"
			}
			phaseWrite(t, root, folder+"/Order."+ext, body(ext, "Order", "Line"))
			phaseWrite(t, root, folder+"/Line."+ext, body(ext, "Line", back))
			phaseWrite(t, root, folder+"/Product."+ext, body(ext, "Product", "Product"))
			for _, strict := range []bool{false, true} {
				policy := "version: 1\nrequire_coverage: true\nrecursive_patterns: true\ndynamic_imports: true\ngroups:\n  domain:\n    paths: [\"" + folder + "/**\"]\nrules:\n  domain:\n    deny_cycles: true\n"
				if strict {
					policy += "    deny_package_cycles: true\n"
				}
				p, err := config.ParseArchitecturePolicy([]byte(policy))
				if err != nil {
					t.Fatal(err)
				}
				r, err := Check(context.Background(), root, p)
				if err != nil {
					t.Fatal(ext, err)
				}
				want := 0
				if loop && strict {
					want = 2
				}
				if r.Violations != want {
					t.Errorf("%s loop=%v strict=%v: %d %+v", ext, loop, strict, r.Violations, r.Findings)
				}
			}
		}
	}
	if _, err := config.ParseArchitecturePolicy([]byte("version: 1\ngroups:\n  domain:\n    paths: [\"app/**\"]\nrules:\n  domain:\n    deny_package_cycles: true\n")); err == nil || !strings.Contains(err.Error(), "requires deny_cycles") {
		t.Fatal(err)
	}
}
