package github

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type discoveryTransport func(*http.Request) (*http.Response, error)

func (f discoveryTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDiscoveryExplicitPublicURL(t *testing.T) {
	for _, bad := range []string{"a/b", "https://github.com.evil.example/a/b", "http://github.com/a/b", "https://github.com/a/..", "https://github.com/o/r?ref=dev", "https://github.com/o/r/file", "https://github.com/o/r%2Fx", "https://github.com/o/r#ref"} {
		if _, ok := PublicDiscoveryRepo(bad); ok {
			t.Errorf("accepted %q", bad)
		}
	}
	name, ok := PublicDiscoveryRepo("https://github.com/example/shop")
	if !ok || name != "example/shop" {
		t.Fatal(name)
	}
	svc := New(Options{})
	sha := strings.Repeat("a", 40)
	status := 200
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }, Transport: discoveryTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected credentials or operation")
		}
		resp := &http.Response{StatusCode: status, Header: make(http.Header)}
		var data []byte
		switch r.URL.String() {
		case "https://api.github.com/repos/example/shop/commits/HEAD":
			if status == 302 {
				resp.Header.Set("Location", "https://elsewhere.invalid")
			}
			data = []byte(sha)
		case "https://codeload.github.com/example/shop/tar.gz/" + sha:
			data = archive(t, map[string]string{"src/billing.ts": "function billing(){}", "src/keys.ts": `const apiKey = "sample-value"`, ".github/workflows/a.yml": "on: push"})
		default:
			t.Fatal("unexpected request", r.URL)
		}
		resp.Body = io.NopCloser(bytes.NewReader(data))
		return resp, nil
	})}
	read := func(tenant string) (*Snapshot, error) {
		return svc.readSnapshot(context.Background(), client, tenant, SourceTarget{Name: "https://github.com/example/shop"})
	}
	snap, err := read("t1")
	if err != nil || snap.Commit != sha || len(snap.Files) != 1 || snap.Files["src/billing.ts"] == "" || snap.Web != "https://github.com/example/shop/blob/"+sha+"/" {
		t.Fatal(snap, err)
	}
	for _, code := range []int{302, 404, 429} {
		status = code
		if _, err := read("t1"); err == nil || code == 429 && !errors.Is(err, ErrDiscoveryQuota) {
			t.Fatal("accepted after denial or quota", code, err)
		}
	}
	// Ogni organizzazione ha la sua parte della quota anonima: finita la propria, le altre proseguono.
	status = 200
	for range publicTenantQuota {
		svc.takePublic("t2")
	}
	if _, err := read("t2"); !errors.Is(err, ErrDiscoveryQuota) {
		t.Fatal("quota dell'organizzazione non rispettata", err)
	}
	if _, err := read("t3"); err != nil {
		t.Fatal("la quota di un'altra organizzazione blocca anche questa", err)
	}
}
