package routeaudit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixture(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, s := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(p, []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	return root
}
func TestFastAPIRouterPrefixesAndUnresolved(t *testing.T) {
	root := fixture(t, map[string]string{
		"backend/src/example/routes.py": `from fastapi import APIRouter
router = APIRouter(prefix="/students")
@router.get("/{student_id}")
def student(): pass
@router.post("")
def create(): pass
@router.get('/private')
def private(): pass
@router.get(dynamic_path)
def dynamic(): pass
@router.websocket('/live')
def live(): pass
`,
		"backend/src/example/more.py": `from fastapi import APIRouter
router = APIRouter()
@router.get('/unmounted')
def unused(): pass
`,
		"backend/src/example/bootstrap.py": `from fastapi import FastAPI
from example.routes import router as students
def application():
    app=FastAPI()
    app.include_router(students,prefix="/api/v1")
    @app.get('/health')
    def health(): pass
    return app
raise RuntimeError("never execute")
`,
		"tests/test_fake.py": "raise AssertionError('never execute')",
	})
	r, e := Scan(context.Background(), root, Policy{ExternalUses: []ExternalUse{{Method: "GET", Path: "/health", Reason: "supervision"}}})
	if e != nil {
		t.Fatal(e)
	}
	if r.Coverage.PythonProvider != "available" {
		t.Skip("trusted Python provider unavailable")
	}
	if r.Coverage.ResolvedRoutes != 4 || len(r.Declared) != 6 || len(r.External) != 1 || len(r.PotentiallyUnused) != 0 || !r.AdvisoryOnly {
		t.Fatalf("%+v", r)
	}
	got := []string{}
	for _, d := range r.Declared {
		if d.Resolved {
			got = append(got, d.Method+" "+d.Path)
		}
	}
	want := []string{"GET /api/v1/students/private", "GET /api/v1/students/{student_id}", "GET /health", "POST /api/v1/students"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("resolved %v", got)
	}
	var noFrontend, unknown, ws bool
	for _, a := range r.Unresolved {
		noFrontend = noFrontend || a.Code == "NO_LOCAL_FRONTEND_EVIDENCE"
		unknown = unknown || a.Code == "ROUTE_PATH_UNRESOLVED"
	}
	for _, a := range r.Unsupported {
		ws = ws || a.Code == "WEBSOCKET_UNSUPPORTED"
	}
	if !noFrontend || !unknown || !ws {
		t.Fatalf("unresolved %+v unsupported %+v", r.Unresolved, r.Unsupported)
	}
}

func TestRoutesMatchMethodAndTemplatesAndWrappers(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("test with official external TS provider")
	}
	root := fixture(t, map[string]string{
		"src/http/app.js": `import express from "express";
import routes from "./routes.js";
export function createApp(){const app=express();app.use("/api",routes);return app}
`,
		"src/http/routes.js": `import express from "express";
const router=express.Router();
router.get('/students/:id',()=>{});
router.post('/students',()=>{});
router.get('/unused',()=>{});
router.post('/webhook',()=>{});
router.get('/wrongmethod',()=>{});
router.get('/query',()=>{});
router.get('/wrapped',()=>{});
router.get('/students/current',()=>{});
const s="router.get('/false',handler)";
 // router.get('/comment',handler);
const unrelated={get(x){return x}};
unrelated.get('/unrelated',()=>{});
export default router;
`,
		"frontend/src/api.ts": "const API = import.meta.env.BASE ?? '/api';\n" +
			"function send(url: string,options={}) { return fetch(url,options) }\n" +
			"function request(path: string,options={}) {return send(`" +
			"${API}${path}`" + ",options)}\n" +
			"const one=fetch(`" + "${API}/students/${studentId}`" + ");\n" +
			// The same route with a concrete identifier, a proven constant and a type.
			"fetch('/api/students/42');\n" +
			"const first='43';fetch(`" + "${API}/students/${first}`" + ");\n" +
			"const load=(key: number)=>fetch(`" + "${API}/students/${key}`" + ");\n" +
			"fetch('/api/students',{method:'POST'});\n" +
			"fetch('/api/wrongmethod',{method:'POST'});\n" +
			"fetch('/api/query?token=not_disclosed');\n" +
			"request('/wrapped');\n" +
			"fetch('/api/students/current');\n" +
			"const message=\"fetch('/api/unused')\"; // fetch('/api/unused');\n" +
			"fetch(dynamicPath, {method:dynamicMethod});\n" +
			"fetch('https://example.invalid/api/unused');\n" +
			"function locallyShadowed(fetch: (s:string)=>void) {fetch('/api/unused')}\n",
		"frontend/src/App.vue":         "<template><div>Not analyzed</div></template>",
		"frontend/src/example.test.ts": "fetch('/api/unused')",
	})
	r, e := Scan(context.Background(), root, Policy{ExternalUses: []ExternalUse{{Method: "POST", Path: "/api/webhook", Reason: "paiement externe"}}})
	if e != nil {
		t.Fatal(e)
	}
	if r.Coverage.JSProvider != "available" {
		t.Fatalf("TS provider %+v", r.Coverage)
	}
	got := []string{}
	for _, m := range r.Matched {
		got = append(got, m.Route.Method+" "+m.Route.Path)
	}
	want := []string{"GET /api/query", "GET /api/students/:id", "GET /api/students/current", "GET /api/wrapped", "POST /api/students"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("matched %v; declared %+v; calls %+v; observations %+v", got, r.Declared, r.Calls, r.Unresolved)
	}
	// ${studentId} may hold "current"; 42, a constant and a number may not.
	for _, m := range r.Matched {
		if m.Route.Path == "/api/students/:id" && len(m.Calls) != 3 {
			t.Fatalf("%+v", m)
		}
	}
	dynamic := false
	for _, o := range r.Unresolved {
		dynamic = dynamic || o.File == "frontend/src/api.ts" && o.Line == 4 && o.Code == "CLIENT_DYNAMIC"
	}
	if !dynamic {
		t.Fatalf("%+v", r.Unresolved)
	}
	if len(r.Declared) != 8 || len(r.External) != 1 || len(r.PotentiallyUnused) != 2 {
		t.Fatalf("%+v", r)
	}
	for _, x := range r.PotentiallyUnused {
		if x.Path != "/api/unused" && x.Path != "/api/wrongmethod" {
			t.Fatalf("potential %+v", x)
		}
	}
	if len(r.Unsupported) == 0 || len(r.UnmatchedCalls) == 0 {
		t.Fatalf("missing partial evidence %+v", r)
	}
	raw, _ := json.Marshal(r)
	if strings.Contains(string(raw), "not_disclosed") || strings.Contains(string(raw), "example.invalid") {
		t.Fatalf("raw secrets/origin in result")
	}
	repeat, e := Scan(context.Background(), root, Policy{ExternalUses: []ExternalUse{{Method: "POST", Path: "/api/webhook", Reason: "paiement externe"}}})
	if e != nil || !reflect.DeepEqual(r, repeat) {
		t.Fatalf("not canonical: %v", e)
	}
}
func TestPolicyAndCanceledContext(t *testing.T) {
	root := fixture(t, map[string]string{"backend/app.py": "pass"})
	if _, e := Scan(context.Background(), root, Policy{BackendRoots: []string{"../"}}); e == nil {
		t.Fatal("unsafe root")
	}
	if _, e := Scan(context.Background(), root, Policy{ExternalUses: []ExternalUse{{Method: "POST", Path: "/hooks"}}}); e == nil {
		t.Fatal("missing external reason")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, e := Scan(ctx, root, Policy{}); e == nil {
		t.Fatal("cancellation ignored")
	}
}
func TestRealPilotOptional(t *testing.T) {
	root := os.Getenv("DEVDOCTOR_ROUTE_PILOT")
	if root == "" {
		t.Skip("pilot path not configured")
	}
	r, e := Scan(context.Background(), root, Policy{})
	if e != nil {
		t.Fatal(e)
	}
	t.Logf("coverage=%+v declared=%d matched=%d potential=%d unresolved=%d unsupported=%d external=%d", r.Coverage, len(r.Declared), len(r.Matched), len(r.PotentiallyUnused), len(r.Unresolved), len(r.Unsupported), len(r.External))
	for i, x := range r.Declared {
		if i >= 8 {
			break
		}
		t.Logf("route %s %s %t %s:%d", x.Method, x.Path, x.Resolved, x.File, x.Line)
	}
	for i, x := range r.Calls {
		if i >= 8 {
			break
		}
		t.Logf("call %s %s %s", x.Method, x.Path, x.Evidence)
	}
}

func TestAddressTraceSeparatesUnresolvedHelpersFromNoTrace(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("trusted TypeScript provider unavailable")
	}
	root := fixture(t, map[string]string{
		"backend/app.py": `from fastapi import FastAPI
app=FastAPI()
@app.get('/api/v1/visible')
def visible(): pass
@app.get('/api/v1/students/list')
def student_list(): pass
@app.get('/api/v1/students/{id}/receipt')
def receipt(): pass
@app.get('/api/v1/school/summary')
def summary(): pass
@app.get('/api/v1/missing')
def missing(): pass
@app.get('/api/v1/other/method')
def other(): pass
@app.get('/api/v1/comment')
def comment(): pass
@app.get('/api/v1/private')
def private(): pass
@app.get('/api/v1/like')
def similar(): pass
`,
		"frontend/src/index.ts": "import {remote} from './helper';\n" +
			"fetch('/api/v1/visible');\n" +
			"remote('/students/list');\n" +
			"remote(`${unknownBase}/students/${student}/receipt`);\n" +
			"remote(`/api/v1/school/summary${params()}`);\n" +
			"fetch('/api/v1/other/method',{method:'POST'});\n" +
			"// remote('/api/v1/comment');\n" +
			"remote('https://example.invalid/api/v1/private?token=hidden_marker');\n" +
			"remote('/api/v1/liked');\n",
		"frontend/src/helper.ts": "export function remote(path:string){return globalThis.fetch(path,options())}\n",
	})
	r, e := Scan(context.Background(), root, Policy{})
	if e != nil {
		t.Fatal(e)
	}
	if r.Coverage.PythonProvider != "available" {
		t.Skip("trusted Python provider unavailable")
	}
	raw, _ := json.Marshal(r)
	var decoded struct {
		No   []Route `json:"no_frontend_trace"`
		With []struct {
			Route    Route `json:"route"`
			Evidence []struct {
				File string
				Line int
				Kind string
			} `json:"evidence"`
		} `json:"address_without_resolved_call"`
	}
	if e = json.Unmarshal(raw, &decoded); e != nil {
		t.Fatal(e)
	}
	if len(r.Matched) != 1 || len(r.PotentiallyUnused) != 8 || len(decoded.No) != 4 || len(decoded.With) != 4 {
		t.Fatalf("categories not separated: matched=%d legacy=%d no=%d address=%d", len(r.Matched), len(r.PotentiallyUnused), len(decoded.No), len(decoded.With))
	}
	want := map[string]bool{"/api/v1/students/list": true, "/api/v1/students/{id}/receipt": true, "/api/v1/school/summary": true, "/api/v1/other/method": true}
	for _, x := range decoded.With {
		if !want[x.Route.Path] || len(x.Evidence) == 0 || x.Evidence[0].File != "frontend/src/index.ts" || x.Evidence[0].Line <= 0 || x.Evidence[0].Kind == "" {
			t.Fatalf("unexpected trace %+v", x)
		}
	}
	if strings.Contains(string(raw), "hidden_marker") || strings.Contains(string(raw), "example.invalid") {
		t.Fatal("external URL/query leaked")
	}
}

func TestAddressTraceBoundsAndNoGenericSuffix(t *testing.T) {
	routes := []Route{{Method: "GET", Path: "/api/v1/details/item", Resolved: true}, {Method: "GET", Path: "/api/v1/elsewhere/item", Resolved: true}}
	r := Report{PotentiallyUnused: routes}
	f := "frontend/src/trace.ts"
	p := parsedFile{Traces: []addressTrace{{Path: "/item", Line: 1, Kind: "literal"}}}
	for i := 0; i < 12; i++ {
		p.Traces = append(p.Traces, addressTrace{Path: "/details/item", Line: i + 2, Kind: "literal"})
	}
	data := map[string]parsedFile{f: p}
	if e := classifyAddressTraces(context.Background(), &r, data, map[string]source{f: {Frontend: true}}, []string{f}); e != nil {
		t.Fatal(e)
	}
	if len(r.NoFrontendTrace) != 1 || r.NoFrontendTrace[0] != routes[1] || len(r.AddressWithoutResolvedCall) != 1 {
		t.Fatalf("wrong partition %+v", r)
	}
	x := r.AddressWithoutResolvedCall[0]
	if len(x.Evidence) != maxTraceEvidence || x.EvidenceOmitted != 4 || x.Evidence[0].Kind != "suffix_literal" {
		t.Fatalf("trace cap %+v", x)
	}
}

func TestComputedFinalSegmentAddressEvidence(t *testing.T) {
	paths := []Route{
		{Method: "GET", Path: "/platform/schools/{school_id}/settings", Resolved: true},
		{Method: "GET", Path: "/platform/schools/{school_id}/payments", Resolved: true},
		{Method: "POST", Path: "/platform/schools/{school_id}/settings", Resolved: true},
		{Method: "GET", Path: "/platform/organizations/{id}/settings", Resolved: true},
		{Method: "GET", Path: "/platform/schools/{school_id}/settings/details", Resolved: true},
	}
	r := Report{PotentiallyUnused: paths, Calls: []Call{{Method: "GET", Path: "/platform/schools/{*}/{*}", File: "frontend/src/schools.ts", Line: 7}}}
	if err := classifyAddressTraces(context.Background(), &r, nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	if len(r.AddressWithoutResolvedCall) != 2 || len(r.NoFrontendTrace) != 3 || len(r.Matched) != 0 {
		t.Fatalf("computed call incorrectly partitioned: %+v", r)
	}
	for _, a := range r.AddressWithoutResolvedCall {
		if a.Route.Method != "GET" || a.Evidence[0].Kind != "computed_call" || !strings.HasPrefix(a.Route.Path, "/platform/schools/") {
			t.Fatalf("wrong method/prefix: %+v", a)
		}
	}
}

func TestComputedFinalSegmentFromActualClient(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("test with official external TS provider")
	}
	root := fixture(t, map[string]string{
		"backend/src/app.py":     "from fastapi import FastAPI\napp=FastAPI()\n@app.get('/platform/schools/{school_id}/settings')\ndef a(): pass\n@app.get('/platform/schools/{school_id}/payments')\ndef b(): pass\n@app.post('/platform/schools/{school_id}/settings')\ndef c(): pass\n@app.get('/platform/organizations/{id}/settings')\ndef d(): pass\n",
		"frontend/src/client.ts": "export function request(school:string,action:string){return fetch(`/platform/schools/${school}/${action}`)}",
	})
	r, e := Scan(context.Background(), root, Policy{})
	if e != nil {
		t.Fatal(e)
	}
	if r.Coverage.PythonProvider != "available" || r.Coverage.JSProvider != "available" {
		t.Fatalf("provider missing: %+v", r.Coverage)
	}
	if len(r.AddressWithoutResolvedCall) != 2 || len(r.NoFrontendTrace) != 2 || len(r.Matched) != 0 {
		t.Fatalf("computed calls: %+v", r)
	}
}
