package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/discovery"
)

func TestDiscoveryFileSelection(t *testing.T) {
	terms := discovery.Topics("Vogliamo semplificare gli acquisti", "FORN: acquisti urgenti")
	if len(terms) < 2 || terms[0] != "forn" || terms[1] != "acquisti" || slices.Contains(terms, "vogliamo") {
		t.Fatal(terms)
	}
	paths := []string{"forn/x.go", "acquisti/forn.ts", "forn.md", "a.go", "vendor/forn.py", "../../forn.go", ".env", "lib/.keys/forn.go", "credentials/forn.go", "lib/forn.js%00.md", "forn.js.map", "forn.min.js", "forn/../file.go"}
	got := rankPaths(paths, terms)
	if !slices.Equal(got, []string{"acquisti/forn.ts", "forn.md", "forn/x.go"}) {
		t.Fatal(got)
	}
	if !safeContent([]byte("package acquisti")) {
		t.Fatal("valid code discarded")
	}
	for _, p := range [][]byte{nil, {0xff}, []byte(`const apiKey = "sample-value"`), []byte("-----BEGIN PRIVATE KEY-----"), make([]byte, 256*1024+1)} {
		if safeContent(p) {
			t.Fatal("unsafe or empty source")
		}
	}
}

func TestDiscoveryPinnedTree(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.URL.Path != "/repos/lab/catalog/git/trees/abcd" || r.URL.Query().Get("recursive") != "1" {
			t.Errorf("unexpected request %s", r.URL)
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"truncated":true,"tree":[
 {"type":"blob","path":"app.ts","mode":"100644","size":20},
 {"type":"blob","path":"symlink.ts","mode":"120000","size":20},
 {"type":"commit","path":"submodule","mode":"160000","size":20},
 {"type":"blob","path":"large.md","mode":"100644","size":262145}
 ]}`))
	}))
	defer srv.Close()
	hc, err := ghapi.NewHTTPClient(ghapi.Any, "", 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c, err := ghapi.New(ghapi.Options{BaseURL: srv.URL, HTTP: hc, Auth: ghapi.Auth{Mode: "token", Token: "github_pat_test"}})
	if err != nil {
		t.Fatal(err)
	}
	files, partial, err := c.SourcePaths(context.Background(), "lab/catalog", "abcd")
	if err != nil || !partial || !slices.Equal(files, []string{"app.ts"}) {
		t.Fatal(files, partial, err)
	}
}

func TestDiscoveryReferencesStayInsidePinnedTree(t *testing.T) {
	tree := []string{"src/acquisti.ts", "src/helper.ts", "src/lib/Policy.ts", "src/lib/secret.ts", "vendor/lib.ts", "ignored/other.ts"}
	source := map[string]string{
		"src/acquisti.ts": `import {check} from "./helper"
import external from "https://example.test/x"
import value from "./lib/secret"
check()`,
		"src/helper.ts": `import {Policy} from './lib/Policy'
export function check(){ return Policy() }`,
		"src/lib/Policy.ts": strings.Repeat("// unrelated context\n", 210) + "export function Policy(){return acquisti.verify()}",
	}
	read := func(name string) ([]byte, error) {
		b, ok := source[name]
		if !ok {
			t.Fatalf("out of scope read: %s", name)
		}
		return []byte(b), nil
	}
	files, _, err := walkEvidence(context.Background(), "org/source", "abc", tree, []string{"acquisti"}, false, read)
	if err != nil || len(files) != 3 || files[1].Via != "src/acquisti.ts" || files[2].Via != "src/helper.ts" || files[2].Line < 200 || !strings.Contains(files[2].Text, "acquisti.verify") || !strings.Contains(files[2].Reference(), "@abc#L") {
		t.Fatalf("incomplete references: %+v, %v", files, err)
	}
}

func TestDiscoveryEntryPointAndSensitiveContent(t *testing.T) {
	tree := []string{"main.go", "pkg/work/guard.go", "pkg/work/entry.go"}
	read := func(name string) ([]byte, error) {
		switch name {
		case "main.go":
			return []byte("package main\nimport \"org/pkg/work\""), nil
		case "pkg/work/guard.go":
			return []byte("func valid(){ /* autorizzazione */ }"), nil
		default:
			return []byte(`const password="sample-value" // autorizzazione`), nil
		}
	}
	files, partial, err := walkEvidence(context.Background(), "org/source", "abc", tree, []string{"autorizzazione"}, false, read)
	if err != nil || !partial || len(files) != 1 || files[0].Path != tree[1] {
		t.Fatal(files, partial, err)
	}
}
