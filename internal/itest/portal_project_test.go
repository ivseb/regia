//go:build devtools

package itest

import (
	"context"
	"encoding/json"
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
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Il portale dice a chi ha chiesto a che punto è il progetto nato dalla sua richiesta: stato, fasi del piano,
// avanzamento, prossima milestone, ultimo status report pubblicato e chi coordina. Chi ha chiesto non ha permessi
// sui progetti e il progetto non lo apre: i dati passano dal dettaglio della richiesta, senza importi né testi.
func TestPortaleProgettoAvanzamento(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("ppr-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Portale e progetto", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "req@" + slug + ".test", Password: testPassword,
		MemberType: "requester", Roles: []string{"requester"}, Name: "Rita Richiedente"}); err != nil {
		t.Fatal(err)
	}
	pmID, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "pm@" + slug + ".test", Password: testPassword,
		Roles: []string{"editor"}, Name: "Paolo Coordina"})
	if err != nil {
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
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	list := func(v any) []any { l, _ := v.([]any); return l }
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	req := login(t, srv.URL, "req@"+slug+".test", testPassword)

	unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Vendite", "kind": "business_unit"}, http.StatusCreated)
	dr := req.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "title": "Cruscotto vendite",
		"data": map[string]any{"description": "Serve.", "requesting_unit_id": unit["id"]}}, http.StatusCreated)
	el := req.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
	id, key := el["id"].(string), el["key"].(string)
	portal := func() map[string]any {
		t.Helper()
		return req.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
	}

	// Senza progetto il riquadro non c'è.
	if p, ok := portal()["project"]; ok {
		t.Fatalf("senza progetto il portale non deve dire niente del progetto: %v", p)
	}

	// Il progetto della richiesta, col suo piano: due parti nella prima fase, una milestone, chi coordina.
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Cruscotto vendite", "template": "mixed"}, http.StatusCreated)
	pk := prj["key"].(string)
	var tid string
	if err := d.Owner.QueryRow(ctx, `select id::text from tenants where slug = $1`, slug).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, tid, prj["id"], id); err != nil {
		t.Fatal(err)
	}
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"member_id": pmID, "reason": "Il progetto lo coordina lui."}, http.StatusOK)
	phases := list(admin.do("GET", "/api/v1/projects/"+pk+"/plan", nil, http.StatusOK)["phases"])
	if len(phases) < 2 {
		t.Fatalf("servono almeno due fasi: %v", phases)
	}
	first := obj(phases[0])
	item := func(in map[string]any) map[string]any {
		t.Helper()
		in["phase_id"] = first["id"]
		return admin.do("POST", "/api/v1/projects/"+pk+"/items", in, http.StatusCreated)
	}
	done := item(map[string]any{"kind": "work_package", "title": "Raccolta dei bisogni", "delivery_mode": "waterfall"})
	item(map[string]any{"kind": "work_package", "title": "Disegno", "delivery_mode": "waterfall"})
	when := time.Now().AddDate(0, 1, 0).Format(time.DateOnly)
	item(map[string]any{"kind": "milestone", "title": "Bisogni condivisi", "date": when})
	for _, to := range []string{"In corso", "Completato"} {
		admin.do("POST", "/api/v1/elements/"+done["id"].(string)+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}

	// Chi ha chiesto legge l'avanzamento con gli stessi numeri della Panoramica del progetto.
	over := admin.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)
	numbers := obj(over["numbers"])
	pr := obj(portal()["project"])
	pg := obj(pr["progress"])
	if pg["key"] != pk || pg["title"] != "Cruscotto vendite" || pg["state"] != obj(over["project"])["state"] {
		t.Fatalf("progetto nel portale: %v", pg)
	}
	if pg["planned"] != true || pg["progress"] != numbers["progress"] || numbers["progress"].(float64) <= 0 {
		t.Fatalf("avanzamento nel portale %v, nella panoramica %v", pg["progress"], numbers["progress"])
	}
	if got := list(pg["phases"]); len(got) != len(phases) || obj(got[0])["name"] != first["name"] {
		t.Fatalf("fasi del piano nel portale: %v", pg["phases"])
	}
	if ms := obj(pg["next_milestone"]); ms["title"] != "Bisogni condivisi" || ms["date"] != when {
		t.Fatalf("prossima milestone nel portale: %v", pg["next_milestone"])
	}
	co := list(pg["coordinators"])
	if len(co) != 1 || obj(co[0])["name"] != "Paolo Coordina" || obj(co[0])["role"] == "" {
		t.Fatalf("chi coordina: %v", pg["coordinators"])
	}
	if _, ok := pr["report"]; ok {
		t.Fatalf("senza status report pubblicato non se ne parla: %v", pr["report"])
	}

	// Lo status report: in bozza non si vede; pubblicato, ne passano la data, il semaforo e la sintesi di chi coordina.
	sr := admin.do("POST", "/api/v1/projects/"+pk+"/status-reports", map[string]any{}, http.StatusCreated)
	sec := obj(sr["sections"])
	sec["summary"] = "Il collaudo slitta di due settimane."
	sec["risks"] = "Il fornitore chiede 12.000 euro in più."
	sr = admin.do("PATCH", "/api/v1/project-reports/"+sr["id"].(string), map[string]any{"version": sr["version"], "sections": sec, "overall": "amber"}, http.StatusOK)
	if _, ok := obj(portal()["project"])["report"]; ok {
		t.Fatal("uno status report in bozza non deve arrivare al portale")
	}
	sr = admin.do("POST", "/api/v1/project-reports/"+sr["id"].(string)+"/submit", nil, http.StatusOK)
	pr = obj(portal()["project"])
	rep := obj(pr["report"])
	if rep["overall"] != "amber" || rep["period_end"] != sr["period_end"] || rep["submitted_at"] == nil || rep["summary"] != "Il collaudo slitta di due settimane." {
		t.Fatalf("ultimo status report nel portale: %v", pr["report"])
	}
	// Niente importi, niente altre sezioni del report, niente voci del piano.
	raw, err := json.Marshal(pr)
	if err != nil {
		t.Fatal(err)
	}
	for _, no := range []string{"cents", "budget", "12.000", "Raccolta dei bisogni", "Disegno"} {
		if strings.Contains(string(raw), no) {
			t.Fatalf("il riquadro del progetto non deve contenere %q: %s", no, raw)
		}
	}

	// Chi ha chiesto il progetto non lo apre: lo legge solo dalla sua richiesta.
	if res := req.doRaw("GET", "/api/v1/projects/"+pk+"/overview", nil); res.status != http.StatusForbidden && res.status != http.StatusNotFound {
		t.Fatalf("chi ha chiesto non deve aprire la panoramica del progetto: %d", res.status)
	}
	// E una richiesta non sua non la legge, quindi nemmeno il suo progetto.
	other := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Altra richiesta", "description": "Non sua.", "requesting_unit_id": unit["id"]}, http.StatusCreated)
	if res := req.doRaw("GET", "/api/v1/portal/requests/"+other["key"].(string), nil); res.status != http.StatusNotFound && res.status != http.StatusForbidden {
		t.Fatalf("la richiesta di un altro non si apre dal portale: %d", res.status)
	}
}
