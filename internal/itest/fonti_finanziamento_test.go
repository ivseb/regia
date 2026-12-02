package itest

import (
	"context"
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
	"regia/internal/modules/finance"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Fonti di finanziamento (verifica di usabilità, F13): si rinominano, si ricodificano, si disattivano
// e si riattivano; solo chi scrive la finanza; nome vuoto o già usato no; ogni modifica va nel registro.
func TestFontiDiFinanziamento(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("fonti-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Fonti", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, portfolio.Provision, finance.Provision},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "lettore@" + slug + ".test", Name: "Lettore",
		Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	reader := login(t, srv.URL, "lettore@"+slug+".test", testPassword)

	pnrr := admin.do("POST", "/api/v1/finance/funding-sources", map[string]any{"name": "PNRR", "code": "PN"}, http.StatusCreated)
	admin.do("POST", "/api/v1/finance/funding-sources", map[string]any{"name": "Fondi propri"}, http.StatusCreated)
	id := pnrr["id"].(string)
	path := "/api/v1/finance/funding-sources/" + id

	reader.do("PATCH", path, map[string]any{"name": "Altro"}, http.StatusForbidden)
	admin.do("PATCH", path, map[string]any{"name": "  "}, http.StatusUnprocessableEntity)
	admin.do("PATCH", path, map[string]any{"name": "Fondi propri"}, http.StatusUnprocessableEntity)
	admin.do("PATCH", "/api/v1/finance/funding-sources/00000000-0000-0000-0000-000000000000", map[string]any{"active": false}, http.StatusNotFound)

	if r := admin.do("PATCH", path, map[string]any{"name": "PNRR Missione 1", "code": ""}, http.StatusOK); r["name"] != "PNRR Missione 1" || r["code"] != nil || r["active"] != true {
		t.Fatalf("rinomina: %v", r)
	}
	if r := admin.do("PATCH", path, map[string]any{"active": false}, http.StatusOK); r["active"] != false || r["name"] != "PNRR Missione 1" {
		t.Fatalf("disattivazione: %v", r)
	}
	// La fonte spenta resta nell'elenco (per le righe che la usano), in fondo.
	var found map[string]any
	list := admin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["funding_sources"].([]any)
	for _, f := range list {
		if f.(map[string]any)["id"] == id {
			found = f.(map[string]any)
		}
	}
	if found == nil || found["active"] != false || list[len(list)-1].(map[string]any)["id"] != id {
		t.Fatalf("fonte disattivata nell'elenco: %v", list)
	}
	admin.do("PATCH", path, map[string]any{"active": true}, http.StatusOK)

	audit := admin.do("GET", "/api/v1/audit?action=funding_source.update", nil, http.StatusOK)
	if n := len(audit["items"].([]any)); n != 3 {
		t.Fatalf("voci di registro: %d %v", n, audit["items"])
	}
}
