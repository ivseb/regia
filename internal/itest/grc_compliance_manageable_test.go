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
	"regia/internal/modules/grc"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Comandi nuovi per cambiare ciò che si vedeva soltanto (conformità gestibile): il tipo dell'asset
// logico con lo stesso permesso con cui lo si crea, il collegamento di un problema a un lavoro che si
// toglie solo con il permesso di scrittura, le notifiche normative che si correggono e si rimettono
// da fare solo da chi gestisce gli incidenti (e solo su una notifica che c'è).
func TestComplianceManageable(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("gest-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Conformità gestibile", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision, grc.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, role := range map[string]string{"view": "viewer", "arc": "architect"} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: []string{role}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rk := risk.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	view, arch := login(t, srv.URL, "view@"+slug+".test", testPassword), login(t, srv.URL, "arc@"+slug+".test", testPassword)

	// --- Tipo dell'asset logico: lo cambia chi gestisce l'architettura, non chi sola legge.
	asset := arch.do("POST", "/api/v1/architecture/assets", map[string]any{"name": "Area riservata", "kind": "product"}, http.StatusCreated)
	id := asset["id"].(string)
	arch.do("PATCH", "/api/v1/architecture/assets/"+id, map[string]any{"kind": "channel"}, http.StatusNoContent)
	view.do("PATCH", "/api/v1/architecture/assets/"+id, map[string]any{"kind": "service"}, http.StatusForbidden)
	arch.do("PATCH", "/api/v1/architecture/assets/"+id, map[string]any{"kind": "nave"}, http.StatusUnprocessableEntity)
	arch.do("PATCH", "/api/v1/architecture/assets/00000000-0000-0000-0000-000000000000", map[string]any{"kind": "service"}, http.StatusNotFound)
	// L'unità che ne risponde: si sceglie, si toglie, e deve esistere.
	unit := admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Canali", "kind": "department"}, http.StatusCreated)["id"].(string)
	answers := func() string {
		for _, a := range arch.do("GET", "/api/v1/architecture/assets", nil, http.StatusOK)["items"].([]any) {
			if m := a.(map[string]any); m["id"] == id {
				return m["answers"].(string)
			}
		}
		return "?"
	}
	arch.do("PATCH", "/api/v1/architecture/assets/"+id, map[string]any{"owner_unit_id": "00000000-0000-0000-0000-000000000000"}, http.StatusUnprocessableEntity)
	arch.do("PATCH", "/api/v1/architecture/assets/"+id, map[string]any{"owner_unit_id": unit}, http.StatusNoContent)
	if got := answers(); got != "Canali" {
		t.Fatalf("chi ne risponde: %q", got)
	}
	arch.do("PATCH", "/api/v1/architecture/assets/"+id, map[string]any{"owner_unit_id": ""}, http.StatusNoContent)
	if got := answers(); got != "" {
		t.Fatalf("tolta l'unità non ne risponde nessuno: %q", got)
	}
	found := false
	for _, a := range arch.do("GET", "/api/v1/architecture/assets", nil, http.StatusOK)["items"].([]any) {
		if m := a.(map[string]any); m["id"] == id {
			found = true
			if m["kind"] != "channel" {
				t.Fatalf("tipo dopo la modifica: %v", m["kind"])
			}
		}
	}
	if !found {
		t.Fatal("asset non trovato in elenco")
	}

	// --- Togliere il collegamento di un problema a un lavoro: serve il permesso di scrittura; un id che non c'è è 404.
	const none = "00000000-0000-0000-0000-000000000000"
	view.do("DELETE", "/api/v1/problems/links/"+none, nil, http.StatusForbidden)
	admin.do("DELETE", "/api/v1/problems/links/"+none, nil, http.StatusNotFound)

	// --- Notifiche normative: correggere o rimettere da fare chiede di gestire gli incidenti; una notifica che non c'è è 404.
	view.do("POST", "/api/v1/regulatory-notifications/"+none+"/correct", map[string]any{"reason": "errore di battitura"}, http.StatusForbidden)
	view.do("POST", "/api/v1/regulatory-notifications/"+none+"/reopen", map[string]any{"reason": "dovuta"}, http.StatusForbidden)
	admin.do("POST", "/api/v1/regulatory-notifications/"+none+"/correct", map[string]any{"reason": "errore di battitura"}, http.StatusNotFound)
	admin.do("POST", "/api/v1/regulatory-notifications/"+none+"/reopen", map[string]any{"reason": "dovuta"}, http.StatusNotFound)
}
