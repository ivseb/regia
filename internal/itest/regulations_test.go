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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Norme dell'organizzazione (migrazione 0272): senza scelta vale lo schema DORA attivo; solo chi
// amministra i rischi cambia la scelta, che accende o spegne lo schema DORA degli incidenti.
func TestNormeOrganizzazione(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("norme-"+time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Norme", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "viewer@" + slug + ".test", Name: "viewer", Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Work: work.Register(eng), Risk: risk.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	viewer := login(t, srv.URL, "viewer@"+slug+".test", testPassword)
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	schemeActive := func() bool {
		cfg := obj(admin.do("GET", "/api/v1/risk-config", nil, http.StatusOK))
		sl, _ := cfg["schemes"].([]any)
		for _, s := range sl {
			if m := obj(s); m["key"] == "dora" {
				return m["active"] == true
			}
		}
		t.Fatal("schema DORA mancante")
		return false
	}

	// Senza scelta vale lo schema DORA attivo.
	n := obj(admin.do("GET", "/api/v1/regulations", nil, http.StatusOK))
	if n["dora"] != true || n["can_edit"] != true {
		t.Fatalf("norme iniziali: %v", n)
	}
	if v := obj(viewer.do("GET", "/api/v1/regulations", nil, http.StatusOK)); v["dora"] != true || v["can_edit"] != false {
		t.Fatalf("norme lette da chi non amministra: %v", v)
	}
	viewer.do("PUT", "/api/v1/regulations", map[string]any{"dora": false}, http.StatusForbidden)

	// Spegnere DORA disattiva lo schema; riaccenderla lo riattiva.
	if n = obj(admin.do("PUT", "/api/v1/regulations", map[string]any{"dora": false}, http.StatusOK)); n["dora"] != false {
		t.Fatalf("dopo lo spegnimento: %v", n)
	}
	if schemeActive() {
		t.Fatal("lo schema DORA è rimasto attivo")
	}
	if n = obj(admin.do("PUT", "/api/v1/regulations", map[string]any{"dora": true}, http.StatusOK)); n["dora"] != true || !schemeActive() {
		t.Fatalf("dopo la riaccensione: %v", n)
	}
}
