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
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// La pagina di una richiesta nel portale si apre in ogni fase del processo, anche conclusa, respinta o ritirata, e
// anche quando dietro c'è un progetto con un documento che chi ha chiesto approva ma non scrive (dava un errore interno:
// «è l'autore» restava vuoto quando il documento non ha un gruppo autore).
func TestPortalRequestInEveryStage(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("pst-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Portale in ogni fase", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
		_, err := api.ApplyModelFull(ctx, tx, adminID, regulated.ModelKey)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	member, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "req@" + slug + ".test", Password: testPassword,
		MemberType: "requester", Roles: []string{"requester"}, Name: "Rita Richiedente"})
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
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	req := login(t, srv.URL, "req@"+slug+".test", testPassword)

	unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Vendite", "kind": "division"}, http.StatusCreated)
	dr := req.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "title": "Cruscotto vendite",
		"data": map[string]any{"description": "Serve.", "requesting_unit_id": unit["id"]}}, http.StatusCreated)
	el := req.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
	id, key := el["id"].(string), el["key"].(string)

	// Il progetto della richiesta, con chi ha chiesto come referente di business: approva i documenti che scrive qualcun altro.
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Cruscotto vendite"}, http.StatusCreated)
	admin.do("PUT", "/api/v1/elements/"+prj["key"].(string)+"/stakeholders/business_owner", map[string]any{"member_id": member}, http.StatusOK)
	admin.do("POST", "/api/v1/projects/"+prj["key"].(string)+"/document-plan/recalc", nil, http.StatusOK)
	var tid string
	if err := d.Owner.QueryRow(ctx, `select id::text from tenants where slug = $1`, slug).Scan(&tid); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, tid, prj["id"], id); err != nil {
		t.Fatal(err)
	}

	// Tutte le fasi del processo della richiesta, una per una (la categoria e il passaggio nella storia contano
	// entrambi: le concluse leggono com'è finita).
	rows, err := d.Owner.Query(ctx, `select o2.id::text, o2.name, o2.category from elements e
		join options o1 on o1.id = e.state_id
		join options o2 on o2.tenant_id = o1.tenant_id and o2.option_set_id = o1.option_set_id
		where e.id = $1 order by o2.name`, id)
	if err != nil {
		t.Fatal(err)
	}
	type state struct{ id, name, category string }
	states, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (state, error) {
		var s state
		err := r.Scan(&s.id, &s.name, &s.category)
		return s, err
	})
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	prev := "Inviata"
	for _, s := range states {
		if _, err := d.Owner.Exec(ctx, `update elements set state_id = $2 where id = $1`, id, s.id); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Owner.Exec(ctx, `insert into activities (tenant_id, element_id, kind, removed, added) values ($1, $2, 'state',
			jsonb_build_object('name', $3::text), jsonb_build_object('name', $4::text, 'comment', 'Passaggio di prova.'))`, tid, id, prev, s.name); err != nil {
			t.Fatal(err)
		}
		pr := req.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
		if pr["phase"] != s.name || pr["category"] != s.category {
			t.Errorf("fase «%s»: il portale mostra %v (%v)", s.name, pr["phase"], pr["category"])
		}
		approves := false
		for _, a := range list(pr["asks"]) {
			if obj(a)["approver"] == true && obj(a)["author"] == false {
				approves = true
			}
		}
		// Una richiesta conclusa o respinta non chiede più documenti.
		if over := s.category == "done" || s.category == "cancelled"; over && len(list(pr["asks"])) > 0 {
			t.Errorf("fase «%s»: una richiesta conclusa chiede ancora documenti: %v", s.name, pr["asks"])
		} else if !over && !approves {
			t.Errorf("fase «%s»: manca il documento da approvare che chi ha chiesto non scrive: %v", s.name, pr["asks"])
		}
		seen[s.category], prev = true, s.name
	}
	// Respinta da una fase fuori percorso: si dice (e si segna) l'ultima fase del percorso, e un commento che dice dov'è
	// ripresa diventa il collegamento alla nuova richiesta.
	byName := map[string]state{}
	for _, s := range states {
		byName[s.name] = s
	}
	dr2 := req.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": "business_request", "title": "Cruscotto vendite, di nuovo",
		"data": map[string]any{"description": "Serve.", "requesting_unit_id": unit["id"]}}, http.StatusCreated)
	key2 := req.do("POST", "/api/v1/portal/drafts/"+dr2["id"].(string)+"/submit", nil, http.StatusCreated)["key"].(string)
	if _, err := d.Owner.Exec(ctx, `delete from activities where element_id = $1 and kind = 'state'`, id); err != nil {
		t.Fatal(err)
	}
	for i, p := range [][2]string{{"Inviata", "Triage"}, {"Triage", "Da ridecidere"}, {"Da ridecidere", "Respinta"}} {
		if _, err := d.Owner.Exec(ctx, `insert into activities (tenant_id, element_id, kind, removed, added, created_at) values ($1, $2, 'state',
			jsonb_build_object('name', $3::text), jsonb_build_object('name', $4::text, 'comment', 'Passaggio di prova.'), now() + make_interval(secs => $5))`, tid, id, p[0], p[1], i); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Owner.Exec(ctx, `update elements set state_id = $2 where id = $1`, id, byName["Respinta"].id); err != nil {
		t.Fatal(err)
	}
	req.do("POST", "/api/v1/elements/"+key+"/comments", map[string]any{"body": "Riproposta nella campagna nuova come " + key2 + "."}, http.StatusCreated)
	pr := req.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
	marks := map[string]string{}
	for _, x := range list(pr["path"]) {
		marks[obj(x)["name"].(string)], _ = obj(x)["state"].(string)
	}
	if obj(pr["outcome"])["from"] != "Triage" || marks["Triage"] != "stopped" || marks["Bozza"] != "done" || marks["Approvazione"] != "todo" {
		t.Errorf("respinta da «Da ridecidere»: esito %v, passi %v", pr["outcome"], marks)
	}
	if obj(pr["continues_in"])["key"] != key2 {
		t.Errorf("la richiesta che la riprende, dal commento: %v", pr["continues_in"])
	}
	for _, c := range []string{"todo", "done", "cancelled"} {
		if !seen[c] {
			t.Errorf("nessuna fase «%s» provata: %v", c, states)
		}
	}
}
