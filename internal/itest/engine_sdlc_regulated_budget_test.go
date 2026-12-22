//go:build devtools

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

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/regulated"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Il modello regolato fa entrare il comitato investimenti sopra la soglia d'importo del budget, e sotto no.
func TestSdlcRegulatedBudgetCommittee(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("sdlcb-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "SDLC regolato budget", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
		_, err := api.ApplyModelFull(ctx, tx, adminID, regulated.ModelKey)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "fin@" + slug + ".test", Name: "Finanza",
		Password: testPassword, Roles: []string{"editor", "finance"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	fin := login(t, srv.URL, "fin@"+slug+".test", testPassword)

	fy := fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31"}, http.StatusCreated)["id"].(string)
	cats := map[string]string{}
	for _, c := range fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		m := c.(map[string]any)
		cats[m["code"].(string)] = m["id"].(string)
	}
	// invia crea un progetto con un budget dell'importo dato (in centesimi) e lo manda in approvazione.
	invia := func(titolo string, cents int) map[string]any {
		t.Helper()
		prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": titolo}, http.StatusCreated)
		b := fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": prj["key"], "fiscal_year_id": fy,
			"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": cents}}}, http.StatusCreated)
		return fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	}
	grande := invia("Piattaforma dei pagamenti", 60_000_000) // 600.000 euro
	if grande["status"] != "submitted" {
		t.Errorf("budget oltre la soglia: stato %v, atteso «submitted» (decide il comitato investimenti)", grande["status"])
	}
	piccolo := invia("Cruscotto dei reclami", 40_000_000) // 400.000 euro
	if piccolo["status"] == "submitted" {
		t.Errorf("budget sotto la soglia: non doveva aspettare il comitato (%v)", piccolo["status"])
	}
}
