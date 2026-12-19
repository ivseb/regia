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

func TestDiscoveryEvidenceKeepsImplementation(t *testing.T) {
	const file = "internal/core/invoice.go"
	code := "func invoiceTotal(){\n" + strings.Repeat(" // riga di dettaglio\n", 122) + " return confirmedDiscount\n}\n" + strings.Repeat("// ...\n", 500)
	files, _, err := walkEvidence(context.Background(), "lab/shop", "v", []string{file}, []string{"invoice.go", "invoicetotal"}, false, func(string) ([]byte, error) { return []byte(code), nil })
	if err != nil || len(files) != 1 || !strings.Contains(files[0].Text, "return confirmedDiscount") || len([]rune(files[0].Text)) > 2*excerptRunes {
		t.Fatal("named function lost its result or ran over budget")
	}
}

func TestDiscoveryEvidenceJoinsSeparatedRules(t *testing.T) {
	const file = "src/shipping.go"
	primary := Evidence{Path: file, Line: 1, Text: "func shippingRates() { // shipping rates country region\n}\n"}
	text := primary.Text + strings.Repeat("// ...\n", 500) + "func shippingCost() { // shipping country region taxes\n return computeTaxes()\n}"
	terms := []string{"shipping", "rates", "country", "region", "taxes"}
	other, score := companion(text, primary, terms)
	if other.Line <= 490 || !strings.Contains(other.Text, "computeTaxes()") || !strings.HasPrefix(strings.Join(strings.Split(text, "\n")[other.Line-1:], "\n"), other.Text) {
		t.Fatal("complementary calculation missing or cited at wrong line")
	}
	result, changed := addCompanion([]Evidence{primary, {Path: "src/a.go", Text: "country"}, {Path: "src/b.go", Text: "region country"}}, other, score, terms)
	if !changed || len(result) != 3 || result[0] != primary || result[1] != other {
		t.Fatal("must keep the first citation and replace the weakest match")
	}
}

func TestDiscoveryWorkflowOutline(t *testing.T) {
	for _, name := range []string{"config.yml", ".github/workflows/credentials.yml", ".github/workflows/../other.yml", ".github/actions/a.yml", "folder/.github/workflows/a.yml", ".github/workflows/hidden/a.yml"} {
		if safeDiscoveryPath(name) {
			t.Fatalf("unexpected path %s", name)
		}
	}
	if !safeDiscoveryPath(".github/workflows/scan.yml") {
		t.Fatal("missing workflow")
	}
	got := string(workflowOutline([]byte(`on: [push, pull_request]
env:
  PRIVATE: omitted
jobs:
  scan:
    steps:
      - uses: actions/checkout@v4
      - run: omitted
        with:
          text: omitted
  publish:
    uses: example/shared/.github/workflows/upload.yml@main
`)))
	for _, want := range []string{"on: push", "on: pull_request", "job: scan", "uses: actions/checkout@v4", "job: publish", "uses: example/shared/.github/workflows/upload.yml@main"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %s: %q", want, got)
		}
	}
	if strings.Contains(got, "omitted") || strings.Contains(got, "PRIVATE") || !strings.Contains(got, "L7  uses: actions/checkout") {
		t.Fatal(got)
	}
}

func TestDiscoveryCompactWorkflowReferences(t *testing.T) {
	raw := "# header\non: push\n" + strings.Repeat("# omitted\n", 240) + "jobs:\n  scan:\n    uses: example/pipeline/.github/workflows/test.yml@main\n"
	got := string(workflowOutline([]byte(raw)))
	want := "L2  on: push\nL244  job: scan\nL245  uses: example/pipeline/.github/workflows/test.yml@main"
	if got != want {
		t.Fatalf("expected compact outline, got %q", got)
	}
	if workflowLine(got) != 2 || workflowLine(strings.Split(got, "\n")[1]) != 244 {
		t.Fatal("wrong workflow line")
	}
}
