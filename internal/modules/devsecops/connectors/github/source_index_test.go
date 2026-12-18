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
