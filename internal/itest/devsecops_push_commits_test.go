//go:build devtools

package itest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Commit dall'API di push (pipeline senza connettore): il commit che cita una chiave si lega
// all'elemento, la rilettura è idempotente, un servizio sconosciuto si rifiuta, serve
// devsecops.write, e la scheda dell'elemento mostra il commit.
func TestDevsecopsPushCommits(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "dsoc-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Commit", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Requirements: rq, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	list := func(v any) []any { l, _ := v.([]any); return l }

	key := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Fatture in PDF"}, http.StatusCreated)["key"].(string)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Jenkins", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	readTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Lettura", "scopes": []string{"element.read"}}, http.StatusCreated)["token"].(string)
	svc := map[string]any{"name": "fatture-api", "repository": "acme/fatture-api", "provider": "other"}
	at := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC).Format(time.RFC3339)
	body := func() map[string]any {
		return map[string]any{"format": "regia.devsecops/v1", "service": svc, "commits": []any{
			map[string]any{"sha": strings.Repeat("a", 40), "message": key + " genera il PDF\n\nDettagli.", "author": "Anna", "at": at, "url": "https://git.example.test/c/a"},
			map[string]any{"sha": strings.Repeat("b", 40), "message": "pulizia senza chiave", "at": at},
		}}
	}

	// Servizio sconosciuto: rifiutato. Senza permesso: 403.
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/commits", body(), http.StatusUnprocessableEntity)
	bearerDo(t, srv.URL, readTok, "POST", "/api/v1/devsecops/commits", body(), http.StatusForbidden)

	// Con il servizio registrato: un collegamento nuovo; la rilettura non cambia niente.
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/services", map[string]any{"format": "regia.devsecops/v1", "name": "fatture-api", "repository": "acme/fatture-api"}, http.StatusAccepted)
	res := obj(bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/commits", body(), http.StatusAccepted)["result"])
	if res["kind"] != "commits" || res["changed"] != true || !strings.Contains(res["summary"].(string), "1 collegamenti nuovi") {
		t.Fatalf("primo invio: %v", res)
	}
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/commits", body(), http.StatusOK)

	// Commit senza data: rifiutato.
	bad := body()
	bad["commits"] = []any{map[string]any{"sha": "c1", "message": key}}
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/commits", bad, http.StatusUnprocessableEntity)

	// File cambiati, facoltativi: si conservano per il commit legato, non per quello senza chiave;
	// oltre il tetto per commit il push è rifiutato.
	withFiles := body()
	files := []any{map[string]any{"path": "src/pdf/genera.go", "status": "modified", "additions": 12, "deletions": 3}, map[string]any{"path": "src/pdf/genera_test.go", "status": "added", "additions": 40}}
	for _, c := range withFiles["commits"].([]any) {
		c.(map[string]any)["files"] = files
	}
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/commits", withFiles, http.StatusOK)
	var nFiles, adds int
	if err := d.Owner.QueryRow(ctx, `select count(*), coalesce(sum(additions), 0) from element_commit_files f join tenants t on t.id = f.tenant_id where t.slug = $1`, slug).Scan(&nFiles, &adds); err != nil {
		t.Fatal(err)
	}
	if nFiles != 2 || adds != 52 {
		t.Fatalf("file cambiati salvati: %d (righe aggiunte %d)", nFiles, adds)
	}
	many := make([]any, 301)
	for i := range many {
		many[i] = map[string]any{"path": fmt.Sprintf("f%d.go", i)}
	}
	tooMany := body()
	tooMany["commits"].([]any)[0].(map[string]any)["files"] = many
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/commits", tooMany, http.StatusUnprocessableEntity)

	// La scheda dell'elemento ha il commit.
	cs := list(admin.do("GET", "/api/v1/elements/"+key+"/commits", nil, http.StatusOK)["commits"])
	if len(cs) != 1 || obj(cs[0])["sha"] != strings.Repeat("a", 40) || obj(cs[0])["title"] != key+" genera il PDF" || obj(cs[0])["author"] != "Anna" {
		t.Fatalf("commit dell'elemento: %v", cs)
	}
}
