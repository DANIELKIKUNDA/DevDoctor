package routeaudit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInputRules(t *testing.T) {
	doc := decodeYAML([]byte(`components:
  securitySchemes:
    session: {type: http, scheme: bearer}
    key: {type: apiKey, in: header, name: X-Key}
    queryKey: {type: apiKey, in: query, name: clientKey}
security: [{session: []}]
`))
	for _, tc := range []struct {
		name, security string
		facts          inputFacts
		want           string
	}{
		{"global", "", inputFacts{}, "API_AUTH_MISSING"},
		{"disabled", "[]", inputFacts{}, ""},
		{"optional", "[{}, {session: []}]", inputFacts{}, ""},
		{"unsupported", "[{other: []}]", inputFacts{}, "API_AUTH_UNKNOWN"},
		{"dynamic", "", inputFacts{DynamicHeaders: true}, "API_AUTH_UNKNOWN"},
		{"basicNotBearer", "", inputFacts{Headers: []string{"authorization"}, Authorization: "basic"}, "API_AUTH_MISSING"},
		{"and", "[{session: [], key: []}]", inputFacts{Headers: []string{"authorization"}, Authorization: "bearer"}, "API_AUTH_MISSING"},
		{"or", "[{session: []}, {key: []}]", inputFacts{Headers: []string{"x-key"}}, ""},
		{"queryCase", "[{queryKey: []}]", inputFacts{Query: []string{"clientkey"}}, "API_AUTH_MISSING"},
		{"queryKey", "[{queryKey: []}]", inputFacts{Query: []string{"clientKey"}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			op := object{}
			if tc.security != "" {
				op = decodeYAML([]byte("security: " + tc.security))
			}
			rules, ok := inputRules(doc, nil, op, false)
			if !ok {
				t.Fatal(tc)
			}
			r := Report{}
			r.checkInputs(Call{facts: &tc.facts}, rules)
			if tc.want == "" {
				if len(r.APIIssues) > 0 {
					t.Fatal(r.APIIssues)
				}
			} else if len(r.APIIssues) != 1 || r.APIIssues[0].Code != tc.want {
				t.Fatal(r.APIIssues)
			}
		})
	}
}
func TestHTTPMetadata(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"swagger.yaml": `swagger: '2.0'
securityDefinitions:
  client: {type: apiKey, in: header, name: X-Client}
security: [{client: []}]
paths:
  /fees:
    parameters: [{name: old, in: query, required: true, type: string}]
    get:
      parameters:
        - {name: old, in: query, required: false, type: string}
        - {name: year, in: query, required: true, type: string}
        - {name: X-School, in: header, required: true, type: string}
      responses:
        '200':
          schema: {type: object, required: [id], properties: {id: {type: integer}}}
        '400':
          schema: {type: object, required: [error], properties: {error: {type: string}}}
`,
		"backend/app.ts": `import express from 'express';
const app=express();
app.get('/fees',(req,res)=>res.status(400).json({error:'DEMO_VALUE'}));`,
		"frontend/client.ts": `import axios from 'axios';
axios.get('/fees',{params:{year:2026},headers:{'X-CLIENT':'DEMO_HEADER','x-school':'EXAMPLE'}});
fetch('/fees?year=DEMO_QUERY#section',{headers:{'X-Client':'DEMO_HEADER','X-School':'EXAMPLE'}});
fetch('/fees?other=DEMO_QUERY');
fetch('/fees?year=1',{headers:dynamicHeaders});`,
	}
	for name, v := range files {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(v), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r, e := Scan(context.Background(), root, Policy{UseSpec: true})
	if e != nil || r.AuthChecks != 4 || r.InputChecks != 4 || r.StatusChecks != 1 || r.ResponseChecks != 1 || len(r.APIIssues) != 5 {
		t.Fatal(e, r.APIIssues, r.Coverage)
	}
	want := map[string]int{"API_QUERY_MISSING": 4, "API_HEADER_MISSING": 4, "API_AUTH_MISSING": 4, "API_AUTH_UNKNOWN": 5, "API_INPUT_UNKNOWN": 5}
	for _, f := range r.APIIssues {
		if want[f.Code] != f.Line {
			t.Fatal(f)
		}
		delete(want, f.Code)
	}
	b, _ := json.Marshal(r)
	for _, v := range []string{"DEMO_HEADER", "DEMO_QUERY", "DEMO_VALUE", "EXAMPLE", "2026", "x-client", "dynamic_headers"} {
		if strings.Contains(string(b), v) {
			t.Fatal("metadata in output", v)
		}
	}
}
func TestResponseSelection(t *testing.T) {
	for _, tc := range []struct{ status, code string }{
		{"200", "RESPONSE_FIELD_MISSING"}, {"202", ""}, {"404", "RESPONSE_FIELD_MISSING"}, {"", "RESPONSE_STATUS_UNKNOWN"},
	} {
		t.Run("status"+tc.status, func(t *testing.T) {
			schema := func(k string) *shapeRule {
				return &shapeRule{kind: "object", keys: []string{k}, children: map[string]*shapeRule{k: {kind: "boolean", required: true}}}
			}
			r := Report{Declared: []Route{{Method: "GET", Path: "/fees", Resolved: true, status: tc.status, response: "pending:boolean"}}}
			r.checkResponses(map[string]operation{"GET /fees": {statuses: map[string]bool{"200": true, "2XX": true, "default": true}, responses: map[string]*shapeRule{"200": schema("done"), "2XX": schema("pending"), "default": schema("error")}}})
			if tc.code == "" {
				if len(r.APIIssues) != 0 {
					t.Fatal(r.APIIssues)
				}
			} else if len(r.APIIssues) != 1 || r.APIIssues[0].Code != tc.code {
				t.Fatal(r.APIIssues)
			}
		})
	}
}
