package commitsync

import (
	"context"
	"errors"
	"testing"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/contract"
)

// fileSource aggiunge la lettura dei file cambiati.
type fileSource struct {
	fakeSource
	files map[string][]ghapi.ChangedFile
	fail  string // sha per cui la lettura fallisce
	asked []string
}

func (f *fileSource) CommitFiles(_ context.Context, sha string) ([]ghapi.ChangedFile, error) {
	f.asked = append(f.asked, sha)
	if sha == f.fail {
		return nil, errors.New("404 Not Found")
	}
	return f.files[sha], nil
}

func TestReadFiles(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	merged := now.Add(-2 * time.Hour)
	three := 3
	src := &fileSource{fakeSource: fakeSource{
		commits: []ghapi.Commit{commit("c2", "HL-12 pagamento", now.Add(-time.Hour)), commit("c1", "senza chiave", now.Add(-3*time.Hour))},
		pulls:   []ghapi.PullRequest{{Number: 4, Title: "HL-13 carrello", MergedAt: &merged, MergeCommitSHA: "m4", UpdatedAt: merged}},
	}, files: map[string][]ghapi.ChangedFile{
		"c2": {{Filename: "src/pay/iban.go", Status: "modified", Additions: &three, Deletions: &three}, {Filename: ""}},
		"m4": {{Filename: "src/cart/cart.go", Status: "added"}},
	}}
	res, err := Read(context.Background(), src, contract.Service{Name: "ordini"}, Cursor{}, false, now)
	if err != nil {
		t.Fatal(err)
	}
	// Solo i commit con una chiave: il commit senza chiave non costa una chiamata.
	if len(src.asked) != 2 || len(res.Commits) != 2 {
		t.Fatalf("file chiesti per %v, commit %d", src.asked, len(res.Commits))
	}
	if f := res.Commits[0].Files; len(f) != 1 || f[0].Path != "src/pay/iban.go" || *f[0].Additions != 3 {
		t.Fatalf("file di c2: %+v", f)
	}
	if f := res.Commits[1].Files; len(f) != 1 || f[0].Path != "src/cart/cart.go" || f[0].Additions != nil {
		t.Fatalf("file della PR: %+v", f)
	}
	// Un errore dei file è un avviso: i commit restano, senza file.
	src.fail, src.asked = "c2", nil
	res, err = Read(context.Background(), src, contract.Service{Name: "ordini"}, Cursor{}, false, now)
	if err != nil || len(res.Commits) != 2 || len(res.Warnings) != 1 || res.Commits[0].Files != nil || res.Commits[1].Files != nil {
		t.Fatalf("con l'errore: %v, %d commit, avvisi %v", err, len(res.Commits), res.Warnings)
	}
}
