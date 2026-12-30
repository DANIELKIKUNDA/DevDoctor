package routeaudit

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestContracts(t *testing.T) {
	for _, v := range []struct{ name, method, url, file, shape, code string }{
		{"ok", "POST", "/fees/1", "frontend/cash/x.ts", "amount:number", ""},
		{"method", "DELETE", "/fees/1", "frontend/cash/x.ts", "-", "API_METHOD_MISMATCH"},
		{"missing", "GET", "/other", "frontend/cash/x.ts", "-", "API_ROUTE_NOT_FOUND"},
		{"prefix", "POST", "/fees/1", "frontend/cashier/x.ts", "amount:number", "API_CALLER_DENIED"},
		{"type", "POST", "/fees/1", "frontend/cash/x.ts", "amount:string", "API_TYPE_MISMATCH"},
		{"unknown", "POST", "/fees/1", "frontend/cash/x.ts", "amount:?", "API_BODY_UNKNOWN"},
		{"dynamic", "POST", "/fees/1", "frontend/cash/x.ts", "", "API_BODY_UNKNOWN"},
		{"absent", "POST", "/fees/1", "frontend/cash/x.ts", "-", "API_FIELD_MISSING"},
		{"ambiguous", "GET", "/x/2", "frontend/cash/x.ts", "-", "API_AMBIGUOUS"},
	} {
		t.Run(v.name, func(t *testing.T) {
			r := Report{Declared: []Route{{Method: "POST", Path: "/fees/:id", Resolved: true}, {Method: "GET", Path: "/x/:id", Resolved: true}, {Method: "GET", Path: "/x/:name", Resolved: true}}, Calls: []Call{{Method: v.method, File: v.file, Line: 9, Path: v.url, Shape: v.shape}}}
			if e := matchRoutes(context.Background(), &r, Policy{Contracts: []string{"POST /fees/:id frontend/cash amount:number"}}); e != nil {
				t.Fatal(e)
			}
			if v.code == "" {
				if len(r.APIIssues) != 0 || r.ContractCalls != 1 {
					t.Fatal(r)
				}
			} else if len(r.APIIssues) != 1 || r.APIIssues[0].Code != v.code || r.APIIssues[0].Line != 9 {
				t.Fatal(r)
			}
			b, _ := json.Marshal(r)
			if strings.Contains(string(b), "body_shape") {
				t.Fatal("leaked body shape")
			}
		})
	}
}
func TestBadContracts(t *testing.T) {
	for _, a := range [][]string{{"POST /a ../b"}, {"POST /a * k:num"}, {"POST /a * k:number k:string"}, {"POST /a *", "post /a *"}, {"GET /a?b *"}, {"FAKE /a *"}} {
		if _, e := parseContracts(a); e == nil {
			t.Fatal(a)
		}
	}
}
func TestRealParsers(t *testing.T) {
	for _, v := range []struct{ name, server, src string }{
		{"FastAPI", "main.py", "from fastapi import FastAPI\napp=FastAPI()\n@app.post('/fees')\ndef pay(): pass"},
		{"Express", "app.ts", "import express from 'express';const app=express();app.post('/fees',()=>{});"},
		{"Fastify", "app.ts", "import Fastify from 'fastify';const app=Fastify();app.post('/fees',()=>{});"},
	} {
		t.Run(v.name, func(t *testing.T) {
			root := t.TempDir()
			for file, data := range map[string]string{"backend/" + v.server: v.src, "frontend/app.ts": `import axios from "axios";
axios.post("/fees",{amount:42,privateKey:"examplePrivateValue"});
fetch("/fees?token=examplePrivateValue",{method:"POST",body:JSON.stringify({amount:"oops"})});
fetch("/fees",{method:"POST",body:JSON.stringify({...unknown})});`} {
				p := filepath.Join(root, file)
				if e := os.MkdirAll(filepath.Dir(p), 0700); e != nil {
					t.Fatal(e)
				}
				if e := os.WriteFile(p, []byte(data), 0600); e != nil {
					t.Fatal(e)
				}
			}
			r, e := Scan(context.Background(), root, Policy{Contracts: []string{"POST /fees * amount:number", "POST /missing *"}})
			if e != nil || r.ContractCalls != 3 || len(r.APIIssues) != 3 {
				t.Fatal(e, r)
			}
			codes := map[string]bool{}
			for _, i := range r.APIIssues {
				codes[i.Code] = true
			}
			for _, code := range []string{"API_BODY_UNKNOWN", "API_TYPE_MISMATCH", "API_RULE_UNBOUND"} {
				if !codes[code] {
					t.Fatal(codes)
				}
			}
			b, _ := json.Marshal(r)
			for _, s := range []string{"privateKey", "examplePrivateValue", "oops", "body_shape"} {
				if strings.Contains(string(b), s) {
					t.Fatal(s)
				}
			}
		})
	}
}
