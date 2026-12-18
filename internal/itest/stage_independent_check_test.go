//go:build devtools

package itest

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects"
	"regia/internal/platform/db"
)

// La prima firma attesta il lavoro, la seconda lo verifica. Persone e ore
// derivano dalla fase effettiva, anche per incarichi e deleghe sovrapposti.
func TestVerificaIndipendenteFase(t *testing.T) {
	e := newDafareEnv(t)
	u, admin := e.users, e.users["admin"]
	d, ctx := needDB(t), context.Background()
	run := func(fn func(pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, e.ten.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	group := func(name string, people ...string) string {
		t.Helper()
		id := admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": name}, 201)["id"].(string)
		for _, who := range people {
			admin.do("POST", "/api/v1/admin/groups/"+id+"/members", map[string]any{"member_id": u[who].member}, 204)
		}
		return id
	}
	build := group("Esecuzione", "dm1", "dm2")
	review := group("Verifica", "lead", "anna", "spo", "dm2")
	var policy string
	run(func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select id::text from approval_policies where stage=$1`, projects.GatePolicyStage).Scan(&policy); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into delegations (tenant_id,from_member_id,to_member_id,valid_from,valid_to) values (app_tenant(),$1,$2,now()-interval '1 day',now()+interval '1 day')`, u["anna"].member, u["altro"].member)
		return err
	})
	path := "/api/v1/approval-policies/" + policy
	step := func(id string, independent bool) map[string]any {
		return map[string]any{"mode": "any", "independent": independent, "approvers": []any{map[string]any{"group": id}}}
	}
	save := func(enabled bool) {
		t.Helper()
		rules := map[string]any{"rules": []any{map[string]any{"when": map[string]any{}, "steps": []any{step(build, false), step(review, enabled)}}}}
		current := admin.do("GET", path, nil, 200)
		admin.do("PUT", path, map[string]any{"version": current["version"], "rules": rules}, 200)
	}
	save(true)
	key := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Verifica tecnica", "template": "mixed"}, 201)["key"].(string)
	project := "/api/v1/projects/" + key
	phase := func() string {
		return admin.do("POST", project+"/phases", map[string]any{"name": "Verifica lavoro", "gate_enabled": true}, 201)["id"].(string)
	}
	id := phase()
	wp := admin.do("POST", project+"/items", map[string]any{"kind": "work_package", "phase_id": id, "title": "Servizio", "delivery_mode": "waterfall", "assignee_id": u["lead"].member}, 201)
	item := admin.do("POST", project+"/items", map[string]any{"kind": "plan_activity", "parent_id": wp["id"], "title": "Sviluppo", "assignee_id": u["spo"].member}, 201)
	get := func(id string) map[string]any {
		t.Helper()
		for _, ph := range admin.do("GET", project+"/plan", nil, 200)["phases"].([]any) {
			p := ph.(map[string]any)
			if p["id"] == id {
				return p
			}
		}
		t.Fatal("fase assente")
		return nil
	}
	route := get(id)["route"].(map[string]any)
	last := route["entries"].([]any)[1].(map[string]any)
	if route["gap"] != false || last["independent"] != true || last["contributors"] != float64(3) || jsonString(last["names"]) != `["Anna"]` || jsonString(last["substitutes"]) != `["Altro"]` {
		t.Fatalf("anteprima: %v", route)
	}
	ask := func(id string) []string {
		t.Helper()
		r := admin.do("POST", "/api/v1/plan-phases/"+id+"/gate", nil, 200)
		var ids []string
		run(func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `select array(select id::text from approval_steps where request_id=$1 order by ordinal)`, r["gate_request_id"]).Scan(&ids)
		})
		return ids
	}
	decide := func(who, id string, want int) {
		t.Helper()
		u[who].do("POST", "/api/v1/approvals/steps/"+id+"/decision", map[string]any{"decision": "approved", "comment": "Verifica del lavoro completata"}, want)
	}
	ids := ask(id)
	// Il sostituto conferma il lavoro. Una modifica successiva non riabilita
	// né gli esecutori iniziali né chi ha lavorato dopo l'invio.
	decide("dm2", ids[0], 204)
	save(false)
	admin.do("PATCH", "/api/v1/plan-items/"+wp["id"].(string), map[string]any{"assignee_id": ""}, 200)
	run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into work_logs(tenant_id,element_id,member_id,work_date,minutes) values (app_tenant(),$1,$2,current_date,60)`, item["id"], u["altro"].member)
		return err
	})
	if v := passoAttivo(t, u["lead"], key); v["not_you"] != "contributor" || v["can_decide"] == true {
		t.Fatalf("messaggio per l'esecutore: %v", v)
	}
	for _, who := range []string{"lead", "spo", "dm2", "altro"} {
		decide(who, ids[1], 403)
	}
	decide("anna", ids[1], 204)
	if get(id)["gate_status"] != "approved" {
		t.Fatal("manca la verifica finale")
	}
	// L'amministratore può decidere entrambi i passi anche se ha aperto lui la richiesta.
	save(true)
	other := phase()
	names := get(other)["route"].(map[string]any)["entries"].([]any)[1].(map[string]any)
	if jsonString(names["names"]) != `["Anna","Lead","Spo"]` {
		t.Fatalf("due fasi omonime devono distinguere chi vi lavora: %v", names)
	}
	// Nessun verificatore libero sul nuovo WP (compresi story e delega).
	team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, 201)
	agile := admin.do("POST", project+"/items", map[string]any{"kind": "work_package", "phase_id": other, "title": "Portale", "team_id": team["id"], "delivery_mode": "agile", "assignee_id": u["lead"].member}, 201)
	ep := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "epic", "title": "Servizio"}, 201)
	story := admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Pagina", "parent": ep["key"]}, 201)
	run(func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update elements set parent_id=$1,assignee_id=$2 where ref=$3`, agile["id"], u["spo"].member, ep["key"]); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update elements set assignee_id=$1 where ref=$2`, u["anna"].member, story["key"]); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `insert into work_logs(tenant_id,element_id,member_id,work_date,minutes) select app_tenant(),id,$1,current_date,60 from elements where ref=$2`, u["altro"].member, story["key"])
		return err
	})
	if path := get(other)["route"].(map[string]any); path["gap"] != true {
		t.Fatalf("manca l'avviso di copertura: %v", path)
	}
	ids = ask(other)
	for _, stepID := range ids {
		decide("admin", stepID, 204)
		var marked bool
		if err := d.Owner.QueryRow(ctx, `select (payload->>'by_admin')::boolean from audit_log where tenant_id=$1 and action='approval.decision' and entity_id=$2`, e.ten.TenantID, stepID).Scan(&marked); err != nil || !marked {
			t.Fatalf("decisione d'ufficio: %v, %v", marked, err)
		}
	}
	if get(other)["gate_status"] != "approved" {
		t.Fatal("intervento amministrativo incompleto")
	}
}
