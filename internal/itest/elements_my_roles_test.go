//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Il dettaglio dice a chi guarda i suoi ruoli sull'elemento anche quando li ha da un gruppo: chi lavora le richieste
// del gruppo e ne scrive una non è «chi ha solo chiesto». Per la richiesta dice anche se c'è uno status report inviato.
func TestElementDetailMyRoles(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("myr-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ruoli dal gruppo", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "dm@" + slug + ".test", Password: testPassword,
		Roles: []string{"editor", "requester"}, Groups: []string{"Demand management"}, Name: "Dina Domanda"}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "vw@" + slug + ".test", Password: testPassword,
		Roles: []string{"viewer"}, Name: "Livio Legge"}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Report: report.Register(eng),
		Log:    slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web:    os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	dm := login(t, srv.URL, "dm@"+slug+".test", testPassword)

	unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Sinistri", "kind": "division"}, http.StatusCreated)
	dr := dm.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "title": "Raccolta dei documenti",
		"data": map[string]any{"description": "Serve.", "requesting_unit_id": unit["id"]}}, http.StatusCreated)
	key := dm.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)["key"].(string)

	roles := func(c *user) []string {
		t.Helper()
		var out []string
		for _, r := range c.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["my_roles"].([]any) {
			out = append(out, r.(string))
		}
		return out
	}
	if got := roles(dm); !slices.Contains(got, "demand_manager") || !slices.Contains(got, "requester") {
		t.Fatalf("i ruoli del gruppo e quelli propri devono esserci tutti: %v", got)
	}
	if got := roles(login(t, srv.URL, "vw@"+slug+".test", testPassword)); len(got) != 0 {
		t.Fatalf("chi legge soltanto non ha ruoli sulla richiesta: %v", got)
	}

	reported := func() any {
		t.Helper()
		return dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["demand"].(map[string]any)["reported"]
	}
	sr := admin.do("POST", "/api/v1/demand/requests/"+key+"/status-reports", map[string]any{}, http.StatusCreated)
	if reported() != false {
		t.Fatal("uno status report in bozza non è ancora da leggere")
	}
	sec := sr["sections"].(map[string]any)
	sec["summary"] = "Si parte a marzo."
	path := "/api/v1/status-reports/" + sr["id"].(string)
	admin.do("PATCH", path, map[string]any{"version": sr["version"], "sections": sec, "overall": "green"}, http.StatusOK)
	admin.do("POST", path+"/submit", nil, http.StatusOK)
	if reported() != true {
		t.Fatal("dopo l'invio lo status report c'è")
	}
}
