package architecture

import (
	"context"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/DANIELKIKUNDA/DevDoctor/internal/config"
)

const effectPolicy = `version: 1
require_coverage: true
typescript_ast: true
coverage_scope: ["src/*.ts"]
groups:
  read:
    paths: ["src/*.ts"]
rules:
  read:
    read_only_typescript_clients: ["db", "this.prisma"]
    deny_typescript_clock: true
    deny_typescript_random: true
    deny_typescript_environment: true
`

func TestEffectRules(t *testing.T) {
	for _, bad := range []string{
		strings.Replace(effectPolicy, "ast: true", "ast: false", 1),
		strings.Replace(effectPolicy, "this.prisma", "db", 1),
		strings.Replace(effectPolicy, "this.prisma", "a.b.c", 1),
		strings.Replace(effectPolicy, "clock: true", "clock: unknown", 1),
	} {
		if _, err := config.ParseArchitecturePolicy([]byte(bad)); err == nil {
			t.Fatal("invalid rule accepted")
		}
	}
	p, err := config.ParseArchitecturePolicy([]byte(effectPolicy))
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("requires trusted TypeScript")
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{
		"src/cqrs.ts": `db.user.update({data:{amount:1}})
db["payment"]?.deleteMany()
class Repo { save(){ this.prisma.bill.upsert({}) } }
const table=db.payment; table.create({})
const { update: change }=db.invoice; change({})
db.$executeRaw("UPDATE ...")`,
		"src/clock.ts":    "Date.now(); new Date(); const now=globalThis.Date.now; now(); performance.now()",
		"src/random.ts":   "Math['random'](); globalThis.crypto.randomUUID(); const {random:r}=Math; r()",
		"src/settings.ts": "process.env.SECRET; import.meta.env.MODE",
		"src/clean.ts": `// Date.now(); db.update(fake)
const label="Math.random()"
function local(Math,Date,process,crypto){ return [Date.now(),Math.random(),process.env,crypto.randomUUID()] }
db.invoice.findMany(); other.update({}); new Date("2025-01-01"); Date.parse("2025")
type X=typeof Math.random;
`,
	})
	ctx := newScanReuse(context.Background())
	r, err := Check(ctx, root, p)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, f := range r.Findings {
		counts[f.Code]++
		if f.Line < 1 || f.File == "src/clean.ts" || strings.Contains(f.Import, "SECRET") {
			t.Fatalf("unexpected diagnostic: %+v", f)
		}
	}
	want := map[string]int{"ARCH_TS_CQRS_WRITE": 6, "ARCH_TS_CLOCK": 4, "ARCH_TS_RANDOM": 3, "ARCH_TS_ENV": 2}
	if !reflect.DeepEqual(counts, want) || r.Violations != 15 {
		t.Fatalf("got %v, details %+v", counts, r.Findings)
	}
	plain := p
	plain.Rules = map[string]config.ArchitectureRule{}
	clear, err := Check(ctx, root, plain)
	if err != nil || clear.Violations != 0 {
		t.Fatalf("rules leaked %v %+v", err, clear)
	}
	d := Compare(clear, r)
	if len(d.New) != 15 || len(Compare(r, r).Existing) != 15 || len(Compare(r, clear).Resolved) != 15 {
		t.Fatal("delta mismatch")
	}
	for _, a := range Brief(d).Actions {
		fr, _ := FrenchFinding(a.Code)
		if a.Correction == "" || strings.Contains(fr, "examiner (") {
			t.Fatalf("missing translation %s", a.Code)
		}
	}
}

func TestEffectRulesImportSnapshot(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("requires trusted TypeScript")
	}
	p, err := config.ParseArchitecturePolicy([]byte(effectPolicy))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFixture(t, root, map[string]string{"src/read.ts": "import {run} from './helper';\nrun(db.payment)"})
	ctx := newScanReuse(context.Background())
	for _, operation := range []string{"findMany", "update", "update", "findMany"} {
		writeFixture(t, root, map[string]string{"src/helper.ts": "export const run=(c:any)=>c." + operation + "({})"})
		report, err := Check(ctx, root, p)
		if err != nil {
			t.Fatal(err)
		}
		fresh, err := Check(WithFullArchitectureScan(ctx), root, p)
		if err != nil || !reflect.DeepEqual(fresh.Findings, report.Findings) {
			t.Fatalf("cached and fresh mismatch: %+v %+v %v", report.Findings, fresh.Findings, err)
		}
		var writes []Finding
		for _, f := range report.Findings {
			if f.Code == "ARCH_TS_CQRS_WRITE" {
				writes = append(writes, f)
			}
		}
		if operation == "update" {
			if len(writes) != 1 || writes[0].File != "src/read.ts" || writes[0].Line != 2 {
				t.Fatalf("missing imported write: %+v", report.Findings)
			}
		} else if report.Violations != 0 {
			t.Fatalf("read should pass: %+v", report.Findings)
		}
	}
}
