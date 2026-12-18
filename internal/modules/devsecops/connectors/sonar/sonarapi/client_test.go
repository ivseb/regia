//go:build devtools

package sonarapi

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"regia/internal/devtools/fakesonar"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

func newClient(t *testing.T, base, token, org string) *Client {
	t.Helper()
	c, err := New(Options{BaseURL: base, Token: token, Organization: org, HTTP: http.DefaultClient,
		Sleep: func(context.Context, time.Duration) error { return nil }})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestNormalizeBaseURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://sonar.azienda.it/":          "https://sonar.azienda.it",
		"sonar.azienda.it/sonar/api":         "https://sonar.azienda.it/sonar",
		"https://sonarcloud.io":              "https://sonarcloud.io",
		"https://sonar.azienda.it/sonar/":    "https://sonar.azienda.it/sonar",
		"https://sonar.azienda.it:9000/api/": "https://sonar.azienda.it:9000",
	} {
		got, err := NormalizeBaseURL(in, ghapi.Public)
		if err != nil || got != want {
			t.Errorf("%q: %q %v, atteso %q", in, got, err, want)
		}
	}
	for _, in := range []string{"http://sonar.azienda.it", "https://localhost:9000", "https://10.0.0.5", "https://u:p@sonar.azienda.it", "ftp://x.it"} {
		if _, err := NormalizeBaseURL(in, ghapi.Public); err == nil {
			t.Errorf("%q: atteso un errore", in)
		}
	}
	if _, err := NormalizeBaseURL("http://127.0.0.1:9000", ghapi.Any); err != nil {
		t.Error(err)
	}
	if !IsCloud("https://sonarcloud.io") || !IsCloud("https://sonarqube.us") || IsCloud("https://sonar.azienda.it") {
		t.Error("IsCloud")
	}
	for v, want := range map[string]string{"1.0": "A", "2.0": "B", "5.0": "E", "": "", "7": ""} {
		if got := Rating(v); got != want {
			t.Errorf("Rating(%q) = %q, atteso %q", v, got, want)
		}
	}
}

func TestClientFake(t *testing.T) {
	ctx := context.Background()
	fake := fakesonar.New()
	fake.AddToken("tok-buono")
	fake.Organization = "acme"
	now := time.Now()
	fakesonar.Demo(fake, now)
	for i := 0; i < 600; i++ { // più di una pagina
		fake.Add(&fakesonar.Project{Key: fmt.Sprintf("zz_%03d", i), Name: fmt.Sprintf("zz %03d", i)})
	}
	srv := httptest.NewServer(fake.Handler())
	defer srv.Close()

	bad := newClient(t, srv.URL, "tok-sbagliato", "acme")
	if err := bad.Validate(ctx); StatusOf(err) != 401 || strings.Contains(err.Error(), "tok-sbagliato") {
		t.Fatalf("token sbagliato: %v", err)
	}

	c := newClient(t, srv.URL, "tok-buono", "acme")
	if err := c.Validate(ctx); err != nil {
		t.Fatal(err)
	}
	list, total, err := c.Projects(ctx, 2000)
	if err != nil || total != 603 || len(list) != 603 {
		t.Fatalf("progetti: %d di %d, %v", len(list), total, err)
	}
	if _, _, err := newClient(t, srv.URL, "tok-buono", "").Projects(ctx, 10); StatusOf(err) != 404 {
		t.Fatalf("senza organizzazione: %v", err)
	}
	g, err := c.QualityGate(ctx, "acme_ordini-web", "")
	if err != nil || g.Status != "ERROR" || len(g.Conditions) != 3 || g.Conditions[0].Metric != "new_coverage" || g.Conditions[0].Actual != "62.5" {
		t.Fatalf("gate: %+v %v", g, err)
	}
	g, err = c.QualityGate(ctx, "acme_ordini-web", "release/2.4")
	if err != nil || g.Status != "OK" {
		t.Fatalf("gate del ramo: %+v %v", g, err)
	}
	m, err := c.Measures(ctx, "acme_ordini-web", "")
	if err != nil || m["bugs"] != "3" || m["coverage"] != "58.7" || Rating(m["reliability_rating"]) != "C" {
		t.Fatalf("metriche: %v %v", m, err)
	}
	bs, err := c.Branches(ctx, "acme_ordini-web")
	if err != nil || len(bs) != 2 || !bs[0].Main || bs[0].Analysis == nil || bs[0].Analysis.Unix() != now.Add(-26*time.Hour).Unix() {
		t.Fatalf("rami: %+v %v", bs, err)
	}
	if g, err := c.QualityGate(ctx, "acme_strumenti-interni", ""); err != nil || g.Status != "NONE" {
		t.Fatalf("mai analizzato: %+v %v", g, err)
	}
	if _, err := c.QualityGate(ctx, "non-esiste", ""); StatusOf(err) != 404 || !strings.Contains(err.Error(), "non-esiste") {
		t.Fatalf("progetto inesistente: %v", err)
	}
	fake.Deny("acme_catalogo-prodotti")
	if _, err := c.Measures(ctx, "acme_catalogo-prodotti", ""); StatusOf(err) != 403 || !strings.Contains(err.Error(), "Browse") {
		t.Fatalf("progetto negato: %v", err)
	}
	if c.Basic() {
		t.Fatal("Bearer accettato: niente Basic")
	}

	// SonarQube 9.x: il Bearer è rifiutato, il token entra come utente di Basic.
	fake.BasicOnly = true
	old := newClient(t, srv.URL, "tok-buono", "acme")
	if _, _, err := old.Projects(ctx, 10); err != nil || !old.Basic() {
		t.Fatalf("ripiego su Basic: %v %v", err, old.Basic())
	}
	if v := old.Version(ctx); v != fake.Version {
		t.Fatalf("versione %q", v)
	}
}

func TestRateLimit(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.Header.Get("Authorization") != "Bearer t" {
			w.WriteHeader(401)
			return
		}
		if calls == 1 {
			w.Header().Set("Retry-After", "2")
			w.WriteHeader(429)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/measures") {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(429)
			return
		}
		_, _ = w.Write([]byte(`{"valid":true}`))
	}))
	defer srv.Close()
	slept := time.Duration(0)
	c, _ := New(Options{BaseURL: srv.URL, Token: "t", HTTP: http.DefaultClient, Sleep: func(_ context.Context, d time.Duration) error { slept += d; return nil }})
	if err := c.Validate(context.Background()); err != nil || slept != 2*time.Second {
		t.Fatalf("attesa breve: %v %v", err, slept)
	}
	_, err := c.Measures(context.Background(), "x", "")
	if _, ok := IsRateLimited(err); !ok {
		t.Fatalf("attesa lunga: %v", err)
	}
	var e *Error
	if !errors.As(err, &e) || e.Reset.IsZero() {
		t.Fatal(err)
	}
}
