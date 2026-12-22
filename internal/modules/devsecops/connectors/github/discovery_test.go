package github

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"slices"
	"strings"
	"testing"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

func TestDiscoveryFileSelection(t *testing.T) {
	var kept []string
	for _, p := range []string{"forn/x.go", "forn.md", "vendor/forn.py", "../../forn.go", ".env", "lib/.keys/forn.go", "credentials/forn.go", "lib/forn.js%00.md", "forn.js.map", "forn.min.js", "forn/../file.go"} {
		if safeDiscoveryPath(p) {
			kept = append(kept, p)
		}
	}
	if !slices.Equal(kept, []string{"forn/x.go", "forn.md"}) {
		t.Fatal(kept)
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

// archive prepara un archivio come quelli di GitHub, con un collegamento e un file troppo grande da saltare.
func archive(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	headers := []*tar.Header{{Name: "shop-abc/", Typeflag: tar.TypeDir}, {Name: "shop-abc/link.go", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"}}
	files["huge.go"] = strings.Repeat("x", 256*1024+1)
	for name, body := range files {
		headers = append(headers, &tar.Header{Name: "shop-abc/" + name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(body))})
	}
	for _, h := range headers {
		err := tw.WriteHeader(h)
		if h.Typeflag == tar.TypeReg {
			_, x := tw.Write([]byte(files[strings.TrimPrefix(h.Name, "shop-abc/")]))
			err = errors.Join(err, x)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := errors.Join(tw.Close(), zw.Close()); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDiscoveryArchive(t *testing.T) {
	data := archive(t, map[string]string{"src/a.go": "package a", "b.bin": "x"})
	got := map[string]string{}
	each := func(name string, b []byte) error { got[name] = string(b); return nil }
	if err := ghapi.ReadArchive(bytes.NewReader(data), safeDiscoveryPath, each); err != nil || len(got) != 1 || got["src/a.go"] != "package a" {
		t.Fatal(got, err)
	}
	if ghapi.ReadArchive(bytes.NewReader(data[:len(data)/2]), safeDiscoveryPath, each) == nil {
		t.Fatal("truncated archive accepted")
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
	if strings.Contains(got, "omitted") || strings.Contains(got, "PRIVATE") || !strings.Contains(got, "\nuses: actions/checkout") {
		t.Fatal(got)
	}
}
