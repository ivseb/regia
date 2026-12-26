//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
)

// La mappa racconta ogni applicazione con ciò che Regia sa già: descrizione, tecnologie, persone ed esposizione detta dalle
// pipeline. Di un'applicazione riservata chi non la può aprire non riceve nulla.
func TestArchitectureLandscape(t *testing.T) {
	d := needDB(t)
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	e := newEAEnv(t, srv.URL, "landscape")
	const base = "/api/v1/architecture"
	read := func(u *user) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, a := range eaItems(u.do("GET", base+"/landscape", nil, http.StatusOK)) {
			out[a["id"].(string)] = a
		}
		return out
	}

	e.arch.do("PATCH", base+"/applications/"+e.id("A"), map[string]any{"description": "Il sito dove il cliente vede il conto."}, http.StatusOK)
	java := e.arch.do("POST", base+"/technologies", map[string]any{"name": "Java", "version": "8", "end_of_life": "2030-12-31"}, http.StatusCreated)
	e.arch.do("PUT", base+"/applications/A/technologies", map[string]any{"technology_ids": []string{java["id"].(string)}}, http.StatusNoContent)
	e.admin.do("PUT", "/api/v1/elements/"+e.apps["A"]["key"].(string)+"/stakeholders/business_owner", map[string]any{"reason": "Prova", "member_id": e.arch.member}, http.StatusOK)
	ctx, tenantID := context.Background(), e.admin.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"].(map[string]any)["tenant_id"].(string)
	// Due installazioni attive e una ritirata: conta la più aperta tra quelle in funzione.
	if err := d.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `with s as (insert into services (tenant_id, name, application_element_id) values (app_tenant(), 'home', $1) returning id),
			n as (insert into environments (tenant_id, name) values (app_tenant(), 'l1'), (app_tenant(), 'l2'), (app_tenant(), 'l3') returning id, name)
			insert into installations (tenant_id, service_id, environment_id, exposure, retired_at)
			select app_tenant(), s.id, n.id, case n.name when 'l1' then 'internal' when 'l2' then 'restricted' else 'internet' end, case when n.name = 'l3' then now() end from s, n`, e.id("A"))
		return err
	}); err != nil {
		t.Fatal(err)
	}

	all := read(e.view)
	if len(all) != 6 {
		t.Fatalf("applicazioni descritte: %d", len(all))
	}
	a := all[e.id("A")]
	techs, owners := eaList(a["technologies"]), eaList(a["owners"])
	if a["summary"] != "Il sito dove il cliente vede il conto." || a["exposure"] != "restricted" || a["joined"] != false {
		t.Fatalf("home banking: %v", a)
	}
	if len(techs) != 1 || techs[0]["name"] != "Java" || techs[0]["ends"] != "2030-12-31" {
		t.Fatalf("tecnologie: %v", techs)
	}
	if len(owners) != 1 || owners[0]["name"] != "arch" || owners[0]["role"] == "" {
		t.Fatalf("persone: %v", owners)
	}
	if b := all[e.id("B")]; b["exposure"] != "" || len(eaList(b["technologies"])) != 0 || len(eaList(b["owners"])) != 0 {
		t.Fatalf("di B non si sa nulla e non si inventa: %v", b)
	}

	// La pagina dell'applicazione dice la stessa esposizione della mappa.
	for app, want := range map[string]string{"A": "restricted", "B": ""} {
		if p := e.view.do("GET", base+"/profile/"+app, nil, http.StatusOK); p["exposure"] != want {
			t.Fatalf("esposizione di %s nella sua pagina: %v", app, p["exposure"])
		}
	}

	e.admin.do("PUT", "/api/v1/elements/"+e.id("A")+"/confidential", map[string]any{"on": true}, http.StatusOK)
	if _, leaked := read(e.view)[e.id("A")]; leaked {
		t.Fatal("un'applicazione riservata è descritta a chi non la può aprire")
	}
	e.req.do("GET", base+"/landscape", nil, http.StatusForbidden)
}
