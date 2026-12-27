package routeaudit

import (
	"context"
	"os"
	"strings"
	"testing"
)

func TestVueScriptConservativeExtraction(t *testing.T) {
	valid := []struct {
		data, kind string
		line       int
	}{
		{"<script setup>\nfetch('/api/x')\n</script>\n<template><div /></template>", "js", 2},
		{"<!-- commentaire -->\n\n<script setup\n lang='ts'>\nfetch('/api/x')\n</script>", "ts", 5},
		{"\ufeff<script lang=js>fetch('/api/x')</script>", "js", 1},
		{"<template><button @click=\"doSomething\">Test</button></template>\n<script setup lang=\"ts\">\nfetch('/api/x')\n</script>", "ts", 3},
		{"<template><template v-if='x'><div /></template></template>\n<script>fetch('/api/x')</script>", "js", 2},
	}
	for _, x := range valid {
		code, kind, ok := vueScript([]byte(x.data))
		if !ok || kind != x.kind || strings.Count(strings.Split(string(code), "fetch")[0], "\n")+1 != x.line {
			t.Fatalf("%q -> %q, %q, %t", x.data, code, kind, ok)
		}
	}
	for _, s := range []string{
		"<script src='./outside.js'></script>",
		"<script setup>fetch('/a')",
		"<script>fetch('/a')</script><script setup>fetch('/b')</script>",
		"<template><script>fetch('/a')</script></template>",
		"<template><div>not closed<script>fetch('/a')</script>",
		"<template><!-- <script>ignored</script> --><script>fetch('/a')</script></template>",
		"<!-- <script>fetch('/a')</script> -->",
		"<script setup lang='coffee'>fetch('/a')</script>",
		"<script setup bad='x'>fetch('/a')</script>",
	} {
		if _, _, ok := vueScript([]byte(s)); ok {
			t.Fatalf("unsupported accepted: %q", s)
		}
	}
}
func TestVueScriptCallsAndTemplateNotClaimed(t *testing.T) {
	if os.Getenv("DEVDOCTOR_TYPESCRIPT_MODULE") == "" {
		t.Skip("trusted compiler required")
	}
	root := fixture(t, map[string]string{
		"backend/routes.py":         "from fastapi import FastAPI\napp=FastAPI()\n@app.get('/api/found')\ndef found():pass\n@app.get('/api/notfound')\ndef absent():pass\n",
		"frontend/src/view.vue":     "<template><button @click=\"fetch('/api/notfound')\">Not parsed</button></template>\n<script setup lang='ts'>\nfetch('/api/found')\n</script>",
		"frontend/src/external.vue": "<script src='./should-not-execute.js'></script>",
	})
	r, e := Scan(context.Background(), root, Policy{})
	if e != nil {
		t.Fatal(e)
	}
	if len(r.Matched) != 1 || r.Matched[0].Route.Path != "/api/found" || r.Matched[0].Calls[0].Line != 3 || len(r.PotentiallyUnused) != 1 || r.PotentiallyUnused[0].Path != "/api/notfound" {
		t.Fatalf("%+v", r)
	}
	if r.Coverage.FrontendAnalyzed != 1 || r.Coverage.FrontendFiles != 2 {
		t.Fatalf("%+v", r.Coverage)
	}
	found := map[string]bool{}
	for _, o := range r.Unsupported {
		found[o.Code] = true
	}
	if !found["VUE_TEMPLATE_UNSUPPORTED"] || !found["VUE_SCRIPT_UNSUPPORTED"] {
		t.Fatalf("%+v", r.Unsupported)
	}
}
