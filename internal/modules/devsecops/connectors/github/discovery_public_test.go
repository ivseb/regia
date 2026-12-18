package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"regia/internal/modules/discovery"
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
	heads, trees, files, status := 0, 0, 0, 200
	client := &http.Client{Transport: discoveryTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method != "GET" || r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Fatal("unexpected credentials or operation")
		}
		resp := &http.Response{StatusCode: 200, Header: make(http.Header)}
		var data string
		switch r.URL.String() {
		case "https://api.github.com/repos/example/shop/commits/HEAD":
			heads++
			resp.StatusCode = status
			if status == 302 {
				resp.Header.Set("Location", "https://elsewhere.invalid")
			}
			data = sha
		case "https://api.github.com/repos/example/shop/git/trees/" + sha + "?recursive=1":
			trees++
			data = `{"tree":[{"path":"src/billing.ts","type":"blob","size":50,"mode":"100644"},{"path":"link.ts","type":"blob","size":50,"mode":"120000"}]}`
		case "https://raw.githubusercontent.com/example/shop/" + sha + "/src/billing.ts":
			files++
			data = "function billing(){}"
		default:
			t.Fatal("unexpected request", r.URL)
		}
		resp.Body = io.NopCloser(strings.NewReader(data))
		return resp, nil
	})}
	for i := 0; i < 2; i++ {
		src, err := svc.publicDiscovery(context.Background(), client, "t1", name)
		if err != nil || src.sha != sha || !slices.Equal(src.paths, []string{"src/billing.ts"}) {
			t.Fatal(err)
		}
		if b, err := src.read(src.paths[0]); err != nil || !safeContent(b) {
			t.Fatal(err)
		}
	}
	if heads != 2 || trees != 1 || files != 2 {
		t.Fatal(heads, trees, files)
	}
	for _, code := range []int{302, 404, 429} {
		status = code
		_, err := svc.publicDiscovery(context.Background(), client, "t1", name)
		if err == nil || code == 429 && !errors.Is(err, ErrDiscoveryQuota) {
			t.Fatal("cached after denial or quota", code, err)
		}
	}
	// Ogni organizzazione ha la sua parte della quota anonima: finita la propria, le altre proseguono.
	status = 200
	for i := 0; i < publicTenantQuota; i++ {
		svc.takePublic("t2")
	}
	if _, err := svc.publicDiscovery(context.Background(), client, "t2", name); !errors.Is(err, ErrDiscoveryQuota) {
		t.Fatal("quota dell'organizzazione non rispettata", err)
	}
	if _, err := svc.publicDiscovery(context.Background(), client, "t3", name); err != nil {
		t.Fatal("la quota di un'altra organizzazione blocca anche questa", err)
	}
}

func TestDiscoveryTechnicalQuestion(t *testing.T) {
	text := []string{"Nel codice come funziona settleInvoice in invoice_policy.go? Quali limiti devo verificare?"}
	topics := discovery.Topics(text...)
	if slices.Contains(topics, "codice") || slices.Contains(topics, "verificare") {
		t.Fatal(topics)
	}
	terms := DiscoveryCodeTerms(text, topics)
	tree := []string{"README.md", "internal/api/invoice.go", "internal/core/invoice_policy.go", "internal/core/invoice_policy_test.go"}
	hits, _, err := walkEvidence(context.Background(), "org/billing", "v", tree, terms, false, func(file string) ([]byte, error) {
		if file != tree[2] {
			t.Fatalf("unrelated file %s", file)
		}
		return []byte(strings.Repeat("// invoice\n", 340) + "func settleInvoice(){}"), nil
	})
	if err != nil || len(hits) != 1 || hits[0].Line < 300 || !strings.Contains(hits[0].Text, "func settleInvoice") {
		t.Fatal(hits, err)
	}
}

func TestDiscoveryPolicyInVision(t *testing.T) {
	// Repeated interview topics have displaced the user's policy question
	// from the twelve terms used to look up business documents.
	topics := strings.Fields("cve dora critica scadenza servizi sicurezza responsabile vision vulnerabilità discovery gestione domanda")
	for _, question := range []string{
		"Prepara una Vision sulle scadenze delle CVE. Considera la policy predefinita delle vulnerabilità.",
		"Quali sono le regole predefinite per le scadenze delle vulnerabilità sui servizi esposti?",
	} {
		terms := DiscoveryCodeTerms([]string{question}, topics)
		tree := []string{"api/discovery.go", "security/vulncve.go", "security/vulnpolicy.go", "ui/vision.ts"}
		paths := rankPaths(tree, terms)
		if !slices.Contains(paths[:min(2, len(paths))], "security/vulnpolicy.go") || len(terms) > 20 {
			t.Fatalf("question %q got %v for %v", question, paths, terms)
		}
	}
}
