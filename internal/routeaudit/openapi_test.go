package routeaudit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpecBoundaries(t *testing.T) {
	for _, tc := range []struct{ name, doc, code string }{
		{"absent", "", "SPEC_MISSING"},
		{"broken", "{", "SPEC_INVALID"},
		{"duplicate", `{"openapi":"3.0.3","paths":{},"paths":{}}`, "SPEC_INVALID"},
		{"unsupported", `{"openapi":"4.0.0","paths":{}}`, "SPEC_INVALID"},
		{"invalidRef", `{"openapi":"3.0.3","paths":{"/x":{"get":{"responses":{"200":{"$ref":"https://example.invalid/response"}}}}}}`, "SPEC_PARTIAL"},
		{"cycle", `{"openapi":"3.1.0","paths":{"/x":{"get":{"responses":{"200":{"$ref":"#/cycle"}}}}},"cycle":{"$ref":"#/cycle"}}`, "SPEC_PARTIAL"},
		{"mixed", `{"swagger":"2.0","paths":{"/x":{"get":{"responses":{"200":{},"201":{}}}}}}`, "SPEC_PARTIAL"},
		{"prefix", `{"swagger":"2.0","basePath":"/v1","paths":{"/x":{"get":{"responses":{"204":{}}}}}}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Match Scan's canonical root, including Windows short TEMP paths.
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if tc.doc != "" {
				if e := os.WriteFile(filepath.Join(root, "openapi.json"), []byte(tc.doc), 0600); e != nil {
					t.Fatal(e)
				}
			}
			r := Report{}
			ops := r.loadSpec(root)
			if tc.code == "" {
				if _, ok := ops["GET /v1/x"]; !ok || len(r.APIIssues) != 0 {
					t.Fatal(r)
				}
				return
			}
			if len(r.APIIssues) != 1 || r.APIIssues[0].Code != tc.code {
				t.Fatal(r)
			}
		})
	}
}
func TestSpecStatic(t *testing.T) {
	for _, tc := range []struct{ name, value, code string }{
		{"valid", `{"ok":True,"extra":"PRIVATE_VALUE"}`, ""},
		{"wrong", `{"ok":123}`, "RESPONSE_TYPE_MISMATCH"},
		{"missing", `{}`, "RESPONSE_FIELD_MISSING"},
		{"unknown", `get_data()`, "RESPONSE_BODY_UNKNOWN"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for name, body := range map[string]string{
				"backend/main.py": "from fastapi import FastAPI\napp=FastAPI()\n@app.get('/x/{key}')\nasync def read(key):\n    return " + tc.value,
				"frontend/app.ts": "fetch('/x/24');",
				"swagger.json":    `{"swagger":"2.0","paths":{"/x/{id}":{"get":{"responses":{"200":{"schema":{"$ref":"#/definitions/result"}}}}}},"definitions":{"result":{"type":"object","required":["ok"],"properties":{"ok":{"type":"boolean"}}}}}`,
			} {
				p := filepath.Join(root, name)
				if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(p, []byte(body), 0600); e != nil {
					t.Fatal(e)
				}
			}
			r, e := Scan(context.Background(), root, Policy{UseSpec: true})
			if e != nil || r.SpecOperations != 1 || r.ResponseChecks != 1 || r.ContractCalls != 1 {
				t.Fatal(e, r)
			}
			if tc.code == "" {
				if len(r.APIIssues) != 0 {
					t.Fatal(r)
				}
			} else if len(r.APIIssues) != 1 || r.APIIssues[0].Code != tc.code {
				t.Fatal(r)
			}
			b, _ := json.Marshal(r)
			for _, word := range []string{"PRIVATE_VALUE", "extra", "response_shape"} {
				if strings.Contains(string(b), word) {
					t.Fatal(word)
				}
			}
		})
	}
}
