package github

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"regia/internal/modules/discovery"
)

// Le stesse domande vengono ripetute con migliaia di percorsi estranei e
// indice già popolato. Il confronto misura le prove recuperate prima del modello.
func TestDiscoveryEvidenceAcrossApplications(t *testing.T) {
	s := New(Options{})
	cases := []struct{ repo, file, question, body, expected string }{
		{"claims", "core/claims.go", "Quale soglia applica DirectSettlement in claims.go?", "package claims\nfunc DirectSettlement(amount int) bool { return amount > 0 && amount <= 85000 }", "<= 85000"},
		{"payments", "src/refund.ts", "Quale limite applica RefundPolicy agli storni?", "export function RefundPolicy(days: number) { return days <= 14; }", "<= 14"},
		{"warehouse", "inventory/reservation.py", "When does a reservation expire?", "def reservation_expiry():\n    return 3600", "3600"},
		{"orders", "src/Approval.java", "Quali approvazioni richiede il rilascio?", "class Approval { int count = 2; }", "count = 2"},
		{"empty", "src/unused.go", "ZetaQuark", "package operations", ""},
	}
	for _, c := range cases {
		t.Run(c.repo, func(t *testing.T) {
			for _, noise := range []int{0, 5000} {
				repo := "example/" + c.repo
				terms := DiscoveryCodeTerms([]string{c.question}, discovery.Topics(c.question))
				src := &discoverySource{sha: strings.Repeat("a", 40), paths: []string{c.file}, blobs: map[string]string{c.file: "same-key"}}
				for i := range noise {
					src.paths = append(src.paths, fmt.Sprintf("src/other/module%d.go", i))
				}
				src.read = func(path string) ([]byte, error) {
					if path != c.file {
						return []byte("package irrelevant"), nil
					}
					return []byte(c.body), nil
				}
				s.prepareIndex(src, "sample", SourceTarget{Name: repo}, terms)
				files, partial, err := walkEvidence(context.Background(), repo, src.sha, src.paths, terms, false, src.read)
				if err != nil {
					t.Fatal(err)
				}
				files, _, err = expandEvidence(context.Background(), src, repo, files, terms, partial, true)
				if err != nil {
					t.Fatal(err)
				}
				if len(src.visited) > 12 || len(files) > 6 {
					t.Fatal("retrieval budget exceeded")
				}
				if c.expected == "" {
					if len(files) != 0 {
						t.Fatal("unsupported match")
					}
					continue
				}
				if len(files) != 1 || files[0].Repo != repo || files[0].Path != c.file || files[0].Commit != src.sha || files[0].Line != 1 || !strings.Contains(files[0].Text, c.expected) {
					t.Fatalf("unverified evidence with %d other paths: %+v", noise, files)
				}
			}
		})
	}
}
