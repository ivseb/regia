package discovery

import (
	"strings"
	"testing"
)

func TestCodeBoxTools(t *testing.T) {
	b := newCodeBox([]Repo{{Name: "org/app", Commit: "abc", Files: map[string]string{
		"rules/limit_test.go": "Limit in a test",
		"rules/limit.go":      strings.Repeat("Limit\n", 6) + "end",
		"docs/limit.md":       "Limit explained",
		"AGENTS.md":           "Rules live in rules/",
	}}})
	out := b.call("search", []byte(`{"pattern":"LIMIT"}`), nil)
	// Prima il codice, poi le note, per ultime le prove; al più quattro righe per file.
	if lines := strings.Split(strings.TrimSpace(out), "\n"); len(lines) != 6 || lines[0] != "rules/limit.go:1: Limit" || lines[4] != "docs/limit.md:1: Limit explained" {
		t.Fatal(out)
	}
	if out := b.call("list", []byte(`{}`), nil); out != "AGENTS.md\ndocs/\nrules/" {
		t.Fatal(out)
	}
	seen := ""
	if out := b.call("read", []byte(`{"file":"rules/limit.go","from":6,"to":7}`), func(s string) { seen = s }); !strings.HasSuffix(out, "6: Limit\n7: end\n") || seen != "rules/limit.go" {
		t.Fatal(out, seen)
	}
	for _, bad := range []string{`{"pattern":"("}`, `{"pattern":""}`, `no`} {
		if out := b.call("search", []byte(bad), nil); strings.Contains(out, "limit.go") {
			t.Fatal(out)
		}
	}
	if !strings.Contains(b.overview(), "Rules live in rules/") {
		t.Fatal("missing notes")
	}
	// Vale solo una riga mostrata: la quinta di limit.go non lo è mai stata.
	got, ok := b.answer(`{"outcome":"yes","answer":"Sì","evidence":[{"file":"rules/limit.go","line":5,"shows":"x"},{"file":"rules/limit.go","line":7,"shows":"y"},{"file":"other.go","line":1,"shows":"z"}]}`)
	if !ok || len(got.Evidence) != 1 || got.Evidence[0].Line != 7 {
		t.Fatalf("%+v", got)
	}
	if _, ok := b.answer(`{"outcome":"yes","answer":"Sì","evidence":[]}`); ok {
		t.Fatal("answer without proof accepted")
	}
	if _, ok := b.answer(`{"outcome":"no","answer":"No","evidence":[]}`); !ok {
		t.Fatal("missing feature rejected")
	}
}

func TestCodeBoxKeepsRepositoriesApart(t *testing.T) {
	b := newCodeBox([]Repo{{Name: "org/a", Files: map[string]string{"main.go": "one"}}, {Name: "https://github.com/org/b", Files: map[string]string{"main.go": "two"}}})
	b.call("read", []byte(`{"file":"org/b/main.go"}`), nil)
	got, ok := b.answer(`{"outcome":"partial","answer":"In parte","evidence":[{"file":"org/b/main.go","line":1,"shows":"two"},{"file":"org/a/main.go","line":1,"shows":"one"}]}`)
	if !ok || len(got.Evidence) != 1 || got.Evidence[0].Repo != 1 || got.Evidence[0].File != "main.go" {
		t.Fatalf("%+v", got)
	}
}
