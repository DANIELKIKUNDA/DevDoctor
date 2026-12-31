package guard

import (
	"context"
	"strings"
	"testing"
)

func TestPartialScopeAndLegacyImports(t *testing.T) {
	root := t.TempDir()
	write(t, root, "domain/main.py", "from .missing import x\n")
	write(t, root, "infra/data.py", "x=1\n")
	c := Config{Model: "clean", Policy: strings.ReplaceAll(goPolicy, "version: 1", "version: 1\npython_roots: [\".\"]")}
	check := func(state, code string) {
		t.Helper()
		r := Check(context.Background(), root, c)
		if r.State != state || code != "" && (len(r.Issues) != 1 || r.Issues[0].Code != code) {
			t.Fatal(r)
		}
	}
	check(Orange, "ARCH_LOCAL_MISSING")
	c.Policy += "check_relative_imports: false\n"
	check(Green, "")
	c.Policy = strings.Replace(c.Policy, "false", "true", 1)
	check(Red, "ARCH_LOCAL_MISSING")
	write(t, root, "domain/missing.py", "x=2\n")
	check(Green, "")
	write(t, root, "extra.py", "x=3\n")
	check(Orange, "ARCH_PARTIAL_SCOPE")
}
