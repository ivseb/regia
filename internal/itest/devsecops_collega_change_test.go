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
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Collegare un change a una richiesta dalla certificazione o dal rilascio (verifica di usabilità,
// G22): lo fa chi lavora sulla richiesta (demand manager, PM, PMO), non solo l'amministratore, e si
// indica il change anche per numero. Chi non ha il ruolo sulla richiesta già collegata non la
// cambia, chi non ce l'ha su quella scelta non la collega; numero e titolo restano all'amministratore.
func TestCollegaChangeARichiesta(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("cch-"+time.Now().Format("150405.000000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, work.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Change", AdminEmail: "admin@" + slug + ".test", AdminName: "Amministratrice",
		AdminPassword: testPassword, Provision: prov}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dm", "pm", "altro"} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: strings.ToUpper(name[:1]) + name[1:],
			Password: testPassword, Roles: []string{"viewer"}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	srv := api.New(api.Options{DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Requirements: rq, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})), Web: os.DirFS(t.TempDir()), Version: "test", Dev: true,
		SessionTTL: time.Hour, FilesDir: t.TempDir()})
	hs := httptest.NewServer(srv.Handler())
	t.Cleanup(hs.Close)
	t.Cleanup(srv.Close)
	admin := login(t, hs.URL, "admin@"+slug+".test", testPassword)
	u := map[string]*user{}
	for _, name := range []string{"dm", "pm", "altro"} {
		u[name] = login(t, hs.URL, name+"@"+slug+".test", testPassword)
	}

	r1 := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Portale clienti"}, http.StatusCreated)
	r2 := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "App mobile"}, http.StatusCreated)
	k1, k2 := r1["key"].(string), r2["key"].(string)
	admin.do("PUT", "/api/v1/elements/"+k1+"/stakeholders/demand_manager", map[string]any{"reason": "prova", "member_id": u["dm"].member}, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+k2+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": u["pm"].member}, http.StatusOK)

	// Un rilascio della pipeline con un change che nessuna regola collega.
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	rel := bearerDo(t, hs.URL, tok, "POST", "/api/v1/devsecops/releases", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "portale"}, "environment": "prod", "version": "1.0.0", "at": time.Now().UTC().Format(time.RFC3339),
		"change_number": "chg-7781"}, http.StatusAccepted)["result"].(map[string]any)["id"].(string)
	cert := func(who *user) map[string]any {
		return who.do("GET", "/api/v1/devsecops/changes/CHG-7781/certification", nil, http.StatusOK)
	}
	canRel := func(who *user) bool {
		return who.do("GET", "/api/v1/devsecops/releases/"+rel, nil, http.StatusOK)["can_link_request"] == true
	}
	link := func(who *user, body map[string]any, status int) map[string]any {
		return who.do("PATCH", "/api/v1/devsecops/changes/chg-7781", body, status)
	}
	if c := cert(u["altro"]); c["can_link_request"] != false || c["change"].(map[string]any)["request"] != nil {
		t.Fatalf("chi non lavora su richieste non collega: %v", c["can_link_request"])
	}
	if !canRel(u["dm"]) || canRel(u["altro"]) || cert(admin)["can_link_request"] != true {
		t.Fatal("permesso di collegare dal rilascio")
	}
	link(u["altro"], map[string]any{"request": k1}, http.StatusForbidden)
	link(u["pm"], map[string]any{"request": k1}, http.StatusForbidden) // il PM di un'altra richiesta

	// Il demand manager collega per numero (minuscolo) e con l'id della richiesta, come dal selettore.
	if c := link(u["dm"], map[string]any{"request": r1["id"]}, http.StatusOK); c["request_key"] != k1 || c["linked_by"] != "manual" {
		t.Fatalf("collegato dal demand manager: %v", c)
	}
	if req := cert(u["dm"])["change"].(map[string]any)["request"].(map[string]any); req["key"] != k1 {
		t.Fatalf("richiesta nella certificazione: %v", req)
	}
	link(u["dm"], map[string]any{"number": "CHG-9"}, http.StatusForbidden)
	link(u["dm"], map[string]any{"request": k1, "title": "Altro"}, http.StatusForbidden)

	// Il PM di R2 non sposta un change di R1; con il ruolo anche su R1 sì.
	if cert(u["pm"])["can_link_request"] != false || canRel(u["pm"]) {
		t.Fatal("il PM di un'altra richiesta non cambia il collegamento")
	}
	link(u["pm"], map[string]any{"request": k2}, http.StatusForbidden)
	admin.do("PUT", "/api/v1/elements/"+k1+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": u["pm"].member}, http.StatusOK)
	if c := link(u["pm"], map[string]any{"request": k2}, http.StatusOK); c["request_key"] != k2 {
		t.Fatalf("spostato dal PM: %v", c)
	}
	// Ora il demand manager di R1 non lo stacca da R2.
	link(u["dm"], map[string]any{"request": ""}, http.StatusForbidden)
	if c := link(u["pm"], map[string]any{"request": ""}, http.StatusOK); c["request_key"] != nil {
		t.Fatalf("staccato: %v", c)
	}
	link(u["pm"], map[string]any{"request": "DEM-99999"}, http.StatusUnprocessableEntity)
	link(admin, map[string]any{"request": k1}, http.StatusOK)
	admin.do("PATCH", "/api/v1/devsecops/changes/CHG-0000", map[string]any{"request": k1}, http.StatusNotFound)

	var n int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log a join tenants t on t.id = a.tenant_id
		where t.slug = $1 and a.action = 'devsecops.change.link'`, slug).Scan(&n); err != nil || n != 4 {
		t.Fatalf("registro dei collegamenti: %d %v", n, err)
	}
}
