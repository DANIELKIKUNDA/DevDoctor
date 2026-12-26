package architecture

import (
	"context"
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

const contextPolicy = `version: 1
require_coverage: true
python_roots: ["src"]
import_aliases: ["@/=src"]
context_scope: ["src/modules/**"]
bounded_contexts:
  orders:
    paths: ["src/modules/orders/**"]
    allow: ["billing"]
  billing:
    paths: ["src/modules/billing/**"]
    public_paths: ["src/modules/billing/public.py", "src/modules/billing/public.ts"]
groups:
  layer:
    paths: ["src/modules/orders/application/**"]
`

func contextFixture(t *testing.T, root string) {
	writeFixture(t, root, map[string]string{
		"src/modules/orders/application/use.py": "from modules.billing.public import Service\n",
		"src/modules/orders/view.ts":            "import {api} from '@/modules/billing/public';\n",
		"src/modules/billing/public.py":         "class Service: pass\n",
		"src/modules/billing/public.ts":         "export const api = {}\n",
		"src/modules/billing/private.py":        "class Internal: pass\n",
		"src/modules/billing/private.ts":        "export const internal = {}\n",
	})
}

func TestContextBoundariesPublicAndDirection(t *testing.T) {
	p, err := config.ParseArchitecturePolicy([]byte(contextPolicy))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	contextFixture(t, root)
	run := func() Report {
		t.Helper()
		r, err := Check(context.Background(), root, p)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	r := run()
	if r.Violations != 0 || r.ContextCheckedFiles != 6 || r.Coverage["layer"] != 1 || r.ContextCoverage["billing"] != 4 {
		t.Fatalf("%+v", r)
	}
	writeFixture(t, root, map[string]string{
		"src/modules/orders/application/use.py": "from modules.billing.private import Internal\n",
		"src/modules/orders/view.ts":            "import {internal} from '@/modules/billing/private';\n",
		"src/modules/billing/public.py":         "from modules.orders.application import use\n",
	})
	r = run()
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Code]++
	}
	if r.Violations != 3 || counts["ARCH_CONTEXT_PRIVATE_IMPORT"] != 2 || counts["ARCH_CONTEXT_EDGE_FORBIDDEN"] != 1 {
		t.Fatalf("%+v", r)
	}
}

func TestContextDeltaBlocksNewAndUnknownOwner(t *testing.T) {
	root := t.TempDir()
	contextFixture(t, root)
	writeFixture(t, root, map[string]string{"src/modules/orders/application/use.py": "from modules.billing.private import Internal\n"})
	gitTest(t, root, "init", "-q")
	gitTest(t, root, "add", ".")
	gitTest(t, root, "-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-qm", "base")
	base := gitTest(t, root, "rev-parse", "HEAD")
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(contextPolicy)))
	run := func() DeltaReport {
		t.Helper()
		d, err := PinnedDelta(context.Background(), root, base, []byte(contextPolicy), digest)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	d := run()
	if len(d.Existing) != 1 || len(d.New) != 0 {
		t.Fatalf("%+v", d)
	}
	writeFixture(t, root, map[string]string{
		"src/modules/orders/application/use.py": "# moved down\nfrom modules.billing.private import Internal\n",
		"src/modules/orders/view.ts":            "import {internal} from '@/modules/billing/private';\n",
	})
	d = run()
	b := Brief(d)
	if len(d.Existing) != 1 || b.NewCount != 1 || b.ContextCheckedFiles != 6 || b.Actions[0].Code != "ARCH_CONTEXT_PRIVATE_IMPORT" {
		t.Fatalf("%+v %+v", d, b)
	}
	writeFixture(t, root, map[string]string{"src/modules/unknown/probe.py": "pass\n"})
	d = run()
	found := false
	for _, f := range d.New {
		if f.Code == "ARCH_CONTEXT_UNCLASSIFIED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("%+v", d)
	}
}
func TestContextCoverageFailsClosed(t *testing.T) {
	p, err := config.ParseArchitecturePolicy([]byte(contextPolicy))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/modules/orders/application/use.py": "pass\n"})
	r, err := Check(context.Background(), root, p)
	if err != nil || r.Violations != 3 {
		t.Fatalf("%+v %v", r, err)
	}
	for _, f := range r.Findings {
		if f.Code != "ARCH_CONTEXT_EMPTY_COVERAGE" && f.Code != "ARCH_CONTEXT_PUBLIC_EMPTY" {
			t.Fatalf("%+v", f)
		}
	}
}
