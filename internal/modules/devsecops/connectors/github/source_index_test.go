package github

import (
	"context"
	"slices"
	"testing"
)

func TestSourceIndexScope(t *testing.T) {
	s := New(Options{})
	const file = "root/fee.go"
	target := SourceTarget{Name: "org/orders", Repository: "orders", Revision: "first"}
	search := func(tenant, sha, hash string, query string) *discoverySource {
		src := &discoverySource{sha: sha, paths: []string{file}, blobs: map[string]string{file: hash}, read: func(name string) ([]byte, error) { return []byte("func ApplyInsurancePremium() {}"), nil }}
		s.prepareIndex(src, tenant, target, []string{query})
		return src
	}
	src := search("a", "c1", "blob1", "premium")
	if _, err := src.read(file); err != nil {
		t.Fatal(err)
	}
	if len(search("a", "c1", "blob1", "premium").hints) != 0 {
		t.Fatal("preview changed")
	}
	if !slices.Equal(search("a", "c2", "blob1", "premium").hints, []string{file}) {
		t.Fatal("unchanged blob not reused")
	}
	if len(search("a", "c3", "changed", "premium").hints) != 0 || len(search("b", "c1", "blob1", "insurance").hints) != 0 {
		t.Fatal("stale or foreign entry")
	}
	target.Revision = "new"
	if len(search("a", "c2", "blob1", "insurance").hints) != 0 {
		t.Fatal("old grant reused")
	}
}

func TestSourceExpansion(t *testing.T) {
	const name = "org/orders"
	files := []string{"orders.go", "orders_fee.go", "orders_secret.go"}
	src := &discoverySource{sha: "one", paths: files, read: func(path string) ([]byte, error) {
		if path == files[2] {
			t.Fatal("sensitive path requested")
		}
		return []byte("func ApplyPremium() {}"), nil
	}}
	s := New(Options{})
	terms := []string{"orders.go"}
	s.prepareIndex(src, "a", SourceTarget{Name: name}, terms)
	found := []Evidence{{Path: files[0], Text: "func Calculate() { ApplyPremium() }"}}
	src.visited[files[0]] = []byte(found[0].Text)
	hits, _, err := expandEvidence(context.Background(), src, name, found, terms, false, true)
	if err != nil || len(hits) != 2 || hits[1].Path != files[1] || hits[1].Via != files[0] {
		t.Fatalf("expansion %v %v", hits, err)
	}
}

func TestAnalysisBranchNames(t *testing.T) {
	for _, s := range []string{"", "release/2026", "feature/PRJ-4", "stable"} {
		if !ValidSourceBranch(s) {
			t.Fatal(s)
		}
	}
	for _, s := range []string{"..", "bad//name", "../branch", "main^", "refs/heads/main", ".env", "foo.lock", "bad name", "ABC@{0}", "-flag", "abc%2Fname", "?ref=main"} {
		if ValidSourceBranch(s) {
			t.Fatal(s)
		}
	}
}

func TestSourceExpansionExcludesDemoAndRepositoryNoise(t *testing.T) {
	const repo = "org/atlas"
	const demo = "internal/devtools/fakeorders/demo_atlas.go"
	tree := []string{demo, "atlas.go", "billing/invoice.go", "billing/invoice_test.go", "mocks/invoice.ts"}
	build := func(terms []string) *discoverySource {
		src := &discoverySource{sha: "one", paths: tree, read: func(file string) ([]byte, error) {
			if file == "atlas.go" {
				return []byte("package atlas"), nil
			}
			return []byte("func Invoice() {}"), nil
		}}
		New(Options{}).prepareIndex(src, "a", SourceTarget{Name: repo}, terms)
		return src
	}
	terms := []string{"invoice", "atlas"}
	src := build(terms)
	found, _, err := expandEvidence(context.Background(), src, repo, nil, terms, false, true)
	if err != nil || len(found) != 1 || found[0].Path != "billing/invoice.go" || len(src.visited) != 1 {
		t.Fatalf("unexpected evidence %v, %v", found, err)
	}
	if !slices.Contains(build([]string{"demo_atlas.go"}).paths, demo) || !slices.Contains(tree, demo) {
		t.Fatal("explicit file unavailable or cached tree changed")
	}
}

func TestSourceImplementationOutranksAcronym(t *testing.T) {
	terms := []string{"defaultshippingpolicy", "daycount", "sla"}
	paths := []string{"metrics/sla.go", "billing/shipping_policy.go", "metrics/sla_daily.go"}
	ranked := rankPaths(paths, terms)
	if len(ranked) == 0 || ranked[0] != "billing/shipping_policy.go" {
		t.Fatalf("implementation missing: %v", ranked)
	}
}

func TestSourceExpansionRejectsIsolatedAcronym(t *testing.T) {
	const repo = "org/billing"
	src := &discoverySource{sha: "one", paths: []string{"metrics/sla.go"}, read: func(string) ([]byte, error) { return []byte("package sla\nfunc Record() {}"), nil }}
	terms := []string{"shipping", "sla", "sla"}
	New(Options{}).prepareIndex(src, "a", SourceTarget{Name: repo}, terms)
	found := []Evidence{{Path: "billing/shipping.go", Text: "func Shipping() { applySLA() }"}}
	hits, _, err := expandEvidence(context.Background(), src, repo, found, terms, false, true)
	if err != nil || len(hits) != 1 {
		t.Fatalf("unrelated result: %v %v", hits, err)
	}
}

func TestSourceExpansionKeepsStrongMatchesAndReferences(t *testing.T) {
	terms := []string{"shipping", "rates", "order", "invoice", "deadline", "delivery", "sla", "calculate"}
	original := []Evidence{
		{Path: "order.go", Text: "calculate order shipping rates and invoice delivery deadline"},
		{Path: "order.go", Text: "payment"},
		{Path: "metrics.go", Text: "calculate SLA"},
		{Path: "rates.go", Text: "shipping rates", Via: "order.go"},
	}
	found, minimum := focusMatches(original, terms)
	if minimum != 4 || len(found) != 3 || found[1].Path != "order.go" || found[2].Path != "rates.go" {
		t.Fatal(found, minimum)
	}
}
