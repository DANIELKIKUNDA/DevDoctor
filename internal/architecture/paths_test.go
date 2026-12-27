package architecture

import (
	"context"
	"os"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

func TestIndirectPolicy(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"domain/a.py": "from bridge.b import x\n",
		"bridge/b.py": "from infra.c import x\n",
		"infra/c.py":  "from bridge.b import y\n",
	})
	p, err := config.ParseArchitecturePolicy([]byte(`version: 1
require_coverage: true
groups:
  domain:
    paths: ["domain/**"]
  bridge:
    paths: ["bridge/**"]
  infra:
    paths: ["infra/**"]
rules:
  domain:
    deny_reachable: ["infra"]
  bridge:
    deny_cycles: true
`))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(context.Background(), root, p)
	if err != nil || r.Violations != 2 || len(Compare(r, r).Existing) != 2 {
		t.Fatalf("%+v %v", r, err)
	}
	p.Rules = nil
	r, err = Check(context.Background(), root, p)
	if err != nil || r.Violations != 0 {
		t.Fatalf("legacy policy: %+v %v", r, err)
	}
}

func TestViewPathAndHTTP(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("external TypeScript provider required")
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"views/a.ts":     "import {data} from '../vm/bridge'; fetch('/api');",
		"vm/bridge.ts":   "export {data} from '../data/client';",
		"data/client.ts": "import './other'; export const data=1;",
		"data/other.ts":  "import './client';",
	})
	p, err := config.ParseArchitecturePolicy([]byte(`version: 1
require_coverage: true
typescript_ast: true
groups:
  views:
    paths: ["views/**"]
  vm:
    paths: ["vm/**"]
  data:
    paths: ["data/**"]
rules:
  views:
    deny_reachable: ["data"]
    deny_typescript_http: true
  data:
    deny_cycles: true
`))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Check(context.Background(), root, p)
	if err != nil || r.Violations != 4 {
		t.Fatalf("%+v %v", r, err)
	}
}
