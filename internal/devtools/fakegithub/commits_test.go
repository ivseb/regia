//go:build devtools

package fakegithub

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

// I commit con i file cambiati, letti con lo stesso client di Regia.
func TestFakeCommitFiles(t *testing.T) {
	s := New()
	now := time.Now()
	Demo(s, now)
	s.PATs["pat"] = true
	srv := httptest.NewServer(s.Handler())
	defer srv.Close()
	ctx := context.Background()
	cl, err := ghapi.New(ghapi.Options{BaseURL: srv.URL, HTTP: srv.Client(), Auth: ghapi.Auth{Mode: "token", Token: "pat"}})
	if err != nil {
		t.Fatal(err)
	}
	var shas []string
	if err := cl.Commits(ctx, "esempio/ordini-api", "main", now.Add(-30*24*time.Hour), 2, func(c ghapi.Commit) (bool, error) {
		shas = append(shas, c.SHA)
		return false, nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(shas) != 2 {
		t.Fatalf("commit letti: %v", shas)
	}
	files, err := cl.CommitFiles(ctx, "esempio/ordini-api", shas[0])
	if err != nil || len(files) != 2 || files[0].Filename != "src/ordini/totale.ts" || *files[0].Additions != 6 {
		t.Fatalf("file del commit più recente: %+v %v", files, err)
	}
	if _, err := cl.CommitFiles(ctx, "esempio/ordini-api", "inesistente"); err == nil {
		t.Fatal("uno sha sconosciuto deve dare errore")
	}
}
