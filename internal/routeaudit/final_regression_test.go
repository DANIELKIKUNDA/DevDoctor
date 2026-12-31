package routeaudit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func scanReview(t *testing.T, files map[string]string, spec bool) Report {
	t.Helper()
	root := t.TempDir()
	for name, src := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, err := Scan(context.Background(), root, Policy{UseSpec: spec})
	if err != nil || len(r.Unsupported) > 0 || r.Coverage.FrontendAnalyzed != 1 {
		t.Fatal(err, r)
	}
	return r
}

func TestVariablePathAndStaticAssets(t *testing.T) {
	for _, tc := range []struct {
		name, src                  string
		unresolved, calls, missing int
	}{
		{"segment", "fetch(`/fees/${id}`)", 1, 0, 0},
		{"knownTemplate", "fetch(`/known/${id}`)", 0, 1, 0},
		{"concat", "fetch('/fees/' + id)", 1, 0, 0},
		{"static", "fetch('/version.json?v=3'); fetch('/static/icon.svg')", 0, 0, 0},
		{"missing", "fetch('/unknown')", 0, 1, 1},
		{"realJSON", "fetch('/data.json')", 0, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := scanReview(t, map[string]string{"backend/server.ts": `import Fastify from 'fastify'; const app=Fastify(); app.get('/known/:id',async()=>({ok:true}));app.get('/data.json',async()=>({ok:true}));`, "frontend/request.ts": tc.src}, false)
			if len(r.Unresolved) != tc.unresolved || len(r.Calls) != tc.calls || len(r.APIIssues) != tc.missing || tc.missing == 1 && r.APIIssues[0].Code != "API_ROUTE_NOT_FOUND" {
				t.Fatal(r)
			}
		})
	}
}

func TestClosedEnumContracts(t *testing.T) {
	r := scanReview(t, map[string]string{
		"backend/main.py": "from fastapi import FastAPI\napp=FastAPI()\n@app.post('/fees')\nasync def pay():\n    return {'state':'privateValue','nested':{'n':1,'extra':True}}",
		"frontend/pay.ts": `import axios from 'axios';
 axios.post('/fees',{state:'paid',nested:{n:1}});
 axios.post('/fees',{state:'privateValue',nested:{n:2},unexpected:true});`,
		"openapi.yaml": `openapi: 3.0.3
paths:
  /fees:
    post:
      requestBody:
        content:
          application/json:
            schema: {$ref: '#/components/schemas/Fee'}
      responses:
        '200':
          content:
            application/json:
              schema: {$ref: '#/components/schemas/Fee'}
components:
  schemas:
    Fee:
      type: object
      additionalProperties: false
      properties:
        state: {type: string, enum: [paid, pending]}
        nested:
          type: object
          additionalProperties: false
          properties:
            n: {type: integer, enum: [1, 3]}
`}, true)
	counts := map[string]int{}
	for _, i := range r.APIIssues {
		counts[i.Code]++
	}
	if r.ContractCalls != 2 || r.ResponseChecks != 1 || len(r.APIIssues) != 5 {
		t.Fatal(r)
	}
	for code, n := range map[string]int{"API_ENUM_MISMATCH": 2, "RESPONSE_ENUM_MISMATCH": 1, "API_ADDITIONAL_PROPERTY": 1, "RESPONSE_ADDITIONAL_PROPERTY": 1} {
		t.Run(code, func(t *testing.T) {
			if counts[code] != n {
				t.Fatal(counts)
			}
		})
	}
	data, _ := json.Marshal(r)
	if strings.Contains(string(data), "privateValue") || strings.Contains(string(data), "body_shape") {
		t.Fatal("literal exposed")
	}
}

func TestVariableContract(t *testing.T) {
	r := scanReview(t, map[string]string{
		"backend/main.py": "from fastapi import FastAPI\napp=FastAPI()\n@app.post('/fees/{key}')\nasync def pay(key):\n    return {'ok':123}",
		"frontend/app.ts": "import axios from 'axios'; axios.post(`/fees/${id}`,{amount:'wrong'}); fetch(`/fees/${id}`);",
		"swagger.json":    `{"swagger":"2.0","paths":{"/fees/{id}":{"post":{"parameters":[{"in":"body","name":"fee","required":true,"schema":{"type":"object","properties":{"amount":{"type":"number"}}}}],"responses":{"200":{"schema":{"type":"object","properties":{"ok":{"type":"boolean"}}}}}}}}}`,
	}, true)
	if len(r.Unresolved) != 0 || len(r.Matched) != 1 || r.ContractCalls != 1 || r.ResponseChecks != 1 || len(r.APIIssues) != 3 {
		t.Fatal(r)
	}
	want := map[string]bool{"API_METHOD_MISMATCH": true, "API_TYPE_MISMATCH": true, "RESPONSE_TYPE_MISMATCH": true}
	for _, issue := range r.APIIssues {
		delete(want, issue.Code)
	}
	if len(want) > 0 {
		t.Fatal(want, r.APIIssues)
	}
}

func TestAmbiguousVariablePath(t *testing.T) {
	r := scanReview(t, map[string]string{
		"backend/server.ts": `import Fastify from 'fastify';const app=Fastify(); app.get('/fees/:id',async()=>({}));app.get('/fees/:name',async()=>({}));`,
		"frontend/app.ts":   "fetch(`/fees/${id}`);",
	}, false)
	if len(r.Unresolved) != 1 || r.Unresolved[0].Code != "CLIENT_DYNAMIC" || len(r.APIIssues) != 0 || len(r.Matched) != 0 || len(r.Calls) != 0 {
		t.Fatal(r)
	}
}

func TestVariableActionIsNotWrongMethod(t *testing.T) {
	server := `import Fastify from 'fastify';const app=Fastify(); app.put('/m/:id',async()=>({}));app.post('/m/close',async()=>({}));`
	r := scanReview(t, map[string]string{"backend/server.ts": server, "frontend/app.ts": "fetch(`/m/${action}`,{method:'POST'});"}, false)
	if len(r.APIIssues) != 0 || len(r.Unresolved) != 1 || r.Unresolved[0].Code != "CLIENT_DYNAMIC" {
		t.Fatal(r.APIIssues, r.Unresolved)
	}
	r = scanReview(t, map[string]string{"backend/server.ts": server, "frontend/app.ts": "fetch(`/m/${id}`,{method:'DELETE'});"}, false)
	if len(r.APIIssues) != 1 || r.APIIssues[0].Code != "API_METHOD_MISMATCH" {
		t.Fatal(r.APIIssues)
	}
}

func TestLiteralRouteCompetesWithVariable(t *testing.T) {
	routes := func(verbs ...string) string {
		server := "import Fastify from 'fastify';const app=Fastify();"
		for _, v := range verbs {
			server += "app." + v + ",async()=>({}));"
		}
		return server
	}
	both := routes("post('/m/:id'", "post('/m/close'")
	for _, c := range []struct {
		name, server, client string
		dynamic, matched     int
	}{
		{"action", both, "fetch(`/m/${action}`,{method:'POST'});", 1, 0},
		{"order", routes("post('/m/close'", "post('/m/:id'"), "fetch(`/m/${action}`,{method:'POST'});", 1, 0},
		{"unnamed", both, "fetch(`/m/${next()}`,{method:'POST'});", 1, 0},
		{"concatenated", both, "fetch(`/m/${ok ? 'close' : id}`,{method:'POST'});", 1, 0},
		// A name is never a proof.
		{"named like the parameter", both, "fetch(`/m/${meeting.id}`,{method:'POST'});", 1, 0},
		{"identifier", both, "fetch(`/m/${encodeURIComponent(meetingId)}`,{method:'POST'});", 1, 0},
		{"parameter id", both, "function send(id) { return fetch(`/m/${id}`, {method: \"POST\"}); }\nsend(\"close\");", 1, 1},
		{"one route for a parameter id", routes("post('/m/:id'"), "function send(id) { return fetch(`/m/${id}`, {method: \"POST\"}); }\nsend(\"close\");", 0, 1},
		{"concrete identifier", both, "fetch('/m/42',{method:'POST'});", 0, 1},
		// Proven constants, in their scope.
		{"constant", both, "const id='42';fetch(`/m/${id}`,{method:'POST'});", 0, 1},
		{"constant literal route", both, "const id='close';fetch(`/m/${id}`,{method:'POST'});", 0, 1},
		{"variable assigned once", both, "let id='42';fetch(`/m/${id}`,{method:'POST'});", 0, 1},
		{"variable assigned again", both, "let id='42';id=next();fetch(`/m/${id}`,{method:'POST'});", 1, 0},
		{"variable assigned by a pattern", both, "let id='42';({id}=next());fetch(`/m/${id}`,{method:'POST'});", 1, 0},
		{"constant hidden by a parameter", both, "const id='42';const f=(id)=>fetch(`/m/${id}`,{method:'POST'});", 1, 0},
		{"loop variable", both, "for(const id of list)fetch(`/m/${id}`,{method:'POST'});", 1, 0},
		{"inner parameter", both, "function f(id){list.map(id=>fetch(`/m/${id}`,{method:'POST'}))} f('42');", 1, 0},
		// Proven types.
		{"number", both, "const f=(id: number)=>fetch(`/m/${id}`,{method:'POST'});", 0, 1},
		{"number property", both, "interface M {id: number} const f=(m: M)=>fetch(`/m/${encodeURIComponent(m.id)}`,{method:'POST'});", 0, 1},
		{"number conversion", both, "fetch(`/m/${Number(x)}`,{method:'POST'});", 0, 1},
		{"string", both, "const f=(id: string)=>fetch(`/m/${id}`,{method:'POST'});", 1, 0},
		{"unknown type", both, "import {M} from './m';const f=(m: M)=>fetch(`/m/${m.id}`,{method:'POST'});", 1, 0},
		{"assertion is not a proof", both, "const f=(id: any)=>fetch(`/m/${id as number}`,{method:'POST'});", 1, 0},
		{"union with the literal", both, "const f=(a: 'close'|'42')=>fetch(`/m/${a}`,{method:'POST'});", 1, 0},
		{"union without the literal", both, "const f=(a: '41'|'42')=>fetch(`/m/${a}`,{method:'POST'});", 0, 1},
		{"single value type", both, "const f=(a: 'close')=>fetch(`/m/${a}`,{method:'POST'});", 0, 1},
		{"number and numeric route", routes("post('/m/:id'", "post('/m/7'"), "const f=(id: number)=>fetch(`/m/${id}`,{method:'POST'});", 1, 0},
		{"not an identifier", both, "fetch(`/m/${valid}`,{method:'POST'});", 1, 0},
		{"other verb", routes("post('/m/:id'", "get('/m/close'"), "fetch(`/m/${action}`,{method:'POST'});", 0, 1},
		{"other length", routes("post('/m/:id'", "post('/m/close/all'"), "fetch(`/m/${action}`,{method:'POST'});", 0, 1},
		{"other prefix", routes("post('/m/:id'", "post('/n/close'"), "fetch(`/m/${action}`,{method:'POST'});", 0, 1},
		{"later segment", routes("post('/m/:id/x'", "post('/m/close/x'"), "fetch(`/m/${action}/x`,{method:'POST'});", 1, 0},
		{"literal call", both, "fetch('/m/close',{method:'POST'});", 0, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := scanReview(t, map[string]string{"backend/server.ts": c.server, "frontend/app.ts": c.client}, false)
			dynamic := 0
			for _, o := range r.Unresolved {
				if o.Code == "CLIENT_DYNAMIC" {
					dynamic++
				}
			}
			if dynamic != c.dynamic || len(r.Matched) != c.matched || len(r.APIIssues) != 0 {
				t.Fatal(r.Unresolved, r.Matched, r.APIIssues)
			}
			data, _ := json.Marshal(r)
			if strings.Contains(string(data), "variables") {
				t.Fatal("variable names exposed")
			}
		})
	}
}
