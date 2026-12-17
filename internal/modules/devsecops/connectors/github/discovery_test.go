package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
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
