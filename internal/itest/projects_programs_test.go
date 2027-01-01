//go:build devtools

package itest

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/modules/programs"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/db"
)

func TestProgramVisibility(t *testing.T) {
	e := newTracEnv(t)
	const path = "/api/v1/org/programs"
	input := map[string]any{"name": "Digital", "owner": e.pm.member, "mode": "summary", "reason": "Configurazione iniziale",
		"assignments": []any{map[string]any{"member": e.tester.member, "duty": "read", "until": "2000-01-01"}}}
	e.ref.do("POST", path+"/configuration", input, 403)
	preview := requireSQLDocument[programs.SaveView](t, e.admin.doRaw("POST", path+"/configuration?preview=true", input))
	if len(preview.After) != 1 {
		t.Fatal(preview)
	}
	if len(e.pm.do("GET", path, nil, 200)["programs"].([]any)) != 0 {
		t.Fatal("preview was persisted")
	}
	id := requireSQLDocument[programs.SaveView](t, e.admin.doRaw("POST", path+"/configuration", input)).ID
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Titolo privato", "template": "mixed"}, 201)
	key := project["key"].(string)
	e.admin.do("POST", path+"/items", map[string]any{"ref": key, "program": id, "headline": "Canali", "summary": "Nuova versione", "reason": "Condivisione"}, 204)
	e.pm.do("GET", "/api/v1/elements/"+key, nil, 200)
	e.tester.do("GET", "/api/v1/elements/"+key, nil, 404)
	e.ref2.do("GET", "/api/v1/elements/"+key, nil, 404)
	summary := e.ref2.doRaw("GET", path+"/items?program=all", nil)
	items := requireSQLDocument[[]programs.ItemView](t, summary)
	if len(items) != 1 || items[0].Ref != nil || items[0].Milestone != nil {
		t.Fatal("la sintesi deve avere riferimento e scadenza nulli")
	}
	if !strings.Contains(summary.body, "Canali") || strings.Contains(summary.body, "Titolo privato") || strings.Contains(summary.body, key) {
		t.Fatal(summary.body)
	}
	input["id"] = id
	input["revision"] = 1
	input["mode"] = "restricted"
	e.admin.do("POST", path+"/configuration", input, 200)
	e.admin.do("POST", path+"/configuration", input, 409)
	if r := e.ref2.doRaw("GET", path+"/items?program=all", nil); r.status != 200 || strings.Contains(r.body, "Canali") {
		t.Fatal(r)
	}
}

func TestSharedDefect(t *testing.T) {
	e := newTracEnv(t)
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "App Mobile", "code": "MOB"}, 201)
	config := e.admin.do("GET", "/api/v1/org/programs/configuration", nil, 200)
	app := config["applications"].([]any)[0].(map[string]any)["id"]
	team := config["teams"].([]any)[0].(map[string]any)["id"]
	assignments := []any{map[string]any{"member": e.ref.member, "duty": "business"}, map[string]any{"member": e.qa.member, "duty": "delivery"}}
	input := map[string]any{"name": "Retail", "owner": e.pm.member, "mode": "summary", "reason": "Configurazione iniziale",
		"triage": team, "assignments": assignments, "applications": []any{map[string]any{"id": app}}}
	program := e.admin.do("POST", "/api/v1/org/programs/configuration", input, 200)["id"]
	requireSQLDocument[programs.ConfigurationView](t, e.admin.doRaw("GET", "/api/v1/org/programs/configuration", nil))
	const base = "/api/v1/work/defects"
	report := map[string]any{"program": program, "application": app, "request": "11111111-2222-4333-8444-555555555555",
		"origin": "production", "headline": "Bonifico", "impact": "Operazione bloccata", "urgency": "Oggi", "observed": "Errore", "expected": "Conferma", "severity": "high"}
	e.ref2.do("POST", base, report, 403)
	id := e.ref.do("POST", base, report, 201)["id"].(string)
	if e.ref.do("POST", base, report, 201)["id"] != id {
		t.Fatal("duplicate")
	}
	path := base + "/" + id + "/updates"
	change := func(u *user, action string, rev, code int) {
		u.do("POST", path, map[string]any{"revision": rev, "action": action, "message": "Messaggio " + action, "version": "1.0", "environment": "UAT"}, code)
	}
	change(e.ref, "comment", 1, 204)
	change(e.qa, "internal", 1, 204)
	change(e.ref, "analysis", 1, 403)
	change(e.qa, "analysis", 1, 204)
	change(e.qa, "fixing", 1, 409)
	change(e.qa, "fixing", 2, 204)
	change(e.qa, "ready", 3, 204)
	change(e.ref, "verified", 4, 403)
	change(e.qa, "available", 4, 204)
	change(e.ref, "reopened", 5, 204)
	checkTechnicalClose(e, id, change)
	for _, u := range []*user{e.ref, e.qa, e.ref2} {
		res := u.doRaw("GET", base, nil)
		requireSQLDocument[[]programs.DefectView](t, res)
		if strings.Contains(res.body, "Messaggio internal") != (u == e.qa) || strings.Contains(res.body, "Messaggio comment") != (u != e.ref2) {
			t.Fatal(res)
		}
	}
	e.ref.do("GET", "/api/v1/elements/"+id, nil, 404)
	e.ref2.do("GET", "/api/v1/elements/"+id, nil, 404)
	e.qa.do("GET", "/api/v1/elements/"+id, nil, 200)
	checkSharedNotices(t, e.ref, id, true)
	input["id"] = program
	input["revision"] = 1
	input["assignments"] = assignments[1:]
	e.admin.do("POST", "/api/v1/org/programs/configuration", input, 200)
	change(e.ref, "comment", 11, 404)
	checkSharedNotices(t, e.ref, id, false)
}

func checkSharedNotices(t *testing.T, u *user, id string, want bool) {
	t.Helper()
	r := u.doRaw("GET", "/api/v1/notifications", nil)
	if r.status != 200 || strings.Contains(r.body, `"kind":"program"`) != want || strings.Contains(r.body, id) || strings.Contains(r.body, "Messaggio internal") {
		t.Fatalf("unexpected notice visibility %d", r.status)
	}
}

func checkTechnicalClose(e *tracEnv, id string, change func(*user, string, int, int)) {
	e.qa.do("PUT", "/api/v1/work/elements/"+id+"/assignee", map[string]any{"member_id": e.qa.member}, 200)
	move := func(to string, status int) {
		e.qa.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, status)
	}
	for i, stage := range []string{"analysis", "fixing", "ready", "available"} {
		change(e.qa, stage, 6+i, 204)
	}
	for _, to := range []string{"In corso", "In revisione", "Da verificare"} {
		move(to, 200)
	}
	move("Fatto", 422)
	change(e.ref, "verified", 10, 204)
	move("Fatto", 200)
}

func TestProgramAcceptancePlan(t *testing.T) {
	e := newTracEnv(t)
	const base = "/api/v1/testing"
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini", "code": "ORD"}, 201)
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Ordini", "template": "mixed"}, 201)["key"]
	program := func(name string) any {
		return e.admin.do("POST", "/api/v1/org/programs/configuration", map[string]any{"name": name, "owner": e.pm.member, "mode": "summary", "reason": "Configurazione iniziale"}, 200)["id"]
	}
	first, second := program("Retail"), program("Digital")
	epic := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "epic", "title": "Ordini"}, 201)
	story := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Ordini", "parent": epic["key"]}, 201)
	if _, err := testDB.Owner.Exec(context.Background(), `update elements set parent_id=(select id from elements where ref=$1 and tenant_id=$3) where ref=$2 and tenant_id=$3`, project, epic["key"], e.tenantID); err != nil {
		t.Fatal(err)
	}
	makeCycle := func(name string) string {
		c := e.qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": name, "verifies": []any{story["key"]}, "steps": []any{map[string]any{"action": "Fai", "expected": "Succede"}}}, 201)
		id := e.qa.do("POST", base+"/cycles", map[string]any{"name": name, "application": "ORD", "version": "1.0", "kind": "acceptance", "project": project}, 201)["id"].(string)
		e.qa.do("POST", base+"/cycles/"+id+"/items", map[string]any{"cases": []any{c["key"]}, "assignee": e.tester.member}, 200)
		cy := e.qa.do("GET", base+"/cycles/"+id, nil, 200)
		item := cy["items"].([]any)[0].(map[string]any)["id"].(string)
		run := e.tester.do("POST", base+"/items/"+item+"/runs", nil, 200)["id"].(string)
		e.tester.do("PUT", base+"/runs/"+run+"/steps/1", map[string]any{"status": "passed"}, 200)
		e.tester.do("POST", base+"/runs/"+run+"/finish", map[string]any{}, 200)
		return id
	}
	a, b := makeCycle("Digital"), makeCycle("Retail")
	path := base + "/cycles/" + a + "/acceptance-plan"
	e.ref.do("GET", path, nil, 403)
	requireSQLDocument[testmgmt.AcceptancePlanView](t, e.qa.doRaw("GET", path, nil))
	t2 := map[string]any{"program": second, "mandatory": true, "signer": e.ref2.member}
	plan := map[string]any{"targets": []any{map[string]any{"program": first, "mandatory": true, "cycle": a, "signer": e.ref.member}, t2}, "final_member": e.pm.member}
	e.qa.do("PUT", path, plan, 204)
	e.qa.do("PUT", path, plan, 409)
	e.qa.do("PUT", base+"/cycles/"+a, map[string]any{"project": ""}, 422)
	e.qa.do("PUT", base+"/cycles/"+a, map[string]any{"kind": "regression"}, 422)
	e.qa.do("POST", base+"/cycles/"+a+"/acceptance", nil, 422)
	t2["cycle"] = b
	plan["revision"] = 1
	e.qa.do("PUT", path, plan, 204)
	requireSQLDocument[testmgmt.AcceptancePlanView](t, e.qa.doRaw("GET", base+"/cycles/"+b+"/acceptance-plan", nil))
	rule := map[string]any{"kind": "acceptance", "enabled": true, "level": "block", "params": map[string]any{}}
	e.admin.do("PUT", "/api/v1/devsecops/gate/policies/prod", map[string]any{"mode": "block", "rules": []any{rule}, "override_enabled": false, "override_hours": 24}, 200)
	gate := func(want string) {
		g := e.admin.do("POST", "/api/v1/devsecops/gate/preview", map[string]any{"application": "ORD", "environment": "prod", "version": "1.0"}, 200)
		if g["result"] != want {
			t.Fatal(g)
		}
	}
	sign := func(u *user) {
		for _, item := range u.do("GET", "/api/v1/approvals/inbox", nil, 200)["items"].([]any) {
			m := item.(map[string]any)
			if m["approval_subject"] == "test_acceptance" {
				u.do("POST", "/api/v1/approvals/steps/"+m["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, 204)
				return
			}
		}
		t.Fatal("firma mancante")
	}
	e.qa.do("POST", base+"/cycles/"+b+"/acceptance", nil, 200)
	refuseArea(e)
	gate("fail")
	e.qa.do("POST", base+"/cycles/"+b+"/acceptance", nil, 200)
	sign(e.ref2)
	gate("fail")
	e.qa.do("POST", base+"/cycles/"+a+"/acceptance", nil, 200)
	sign(e.ref)
	gate("fail")
	sign(e.pm)
	gate("pass")
	c, d := makeCycle("Alfa"), makeCycle("Beta")
	plan = map[string]any{"targets": []any{map[string]any{"program": first, "mandatory": true, "cycle": c, "signer": e.ref.member}, map[string]any{"program": second, "mandatory": true, "signer": e.ref2.member}}}
	path = base + "/cycles/" + c + "/acceptance-plan"
	e.qa.do("PUT", path, plan, 204)
	e.qa.do("POST", base+"/cycles/"+c+"/acceptance", nil, 200)
	sign(e.ref)
	gate("fail")
	plan["revision"] = 1
	plan["targets"].([]any)[1].(map[string]any)["cycle"] = d
	e.qa.do("PUT", path, plan, 204)
	e.qa.do("POST", base+"/cycles/"+d+"/acceptance", nil, 200)
	sign(e.ref2)
	gate("pass")
	checkAdvisoryAndBody(e, makeCycle("Comitato"), first, second, sign, gate)
}

func refuseArea(e *tracEnv) {
	u := e.ref2
	step := u.do("GET", "/api/v1/approvals/inbox", nil, 200)["items"].([]any)[0].(map[string]any)["step_id"].(string)
	u.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "rejected", "comment": "Correggere e ripresentare"}, 204)
}

func checkAdvisoryAndBody(e *tracEnv, id string, first, second any, sign func(*user), gate func(string)) {
	body := e.admin.do("POST", "/api/v1/governance/bodies", map[string]any{"name": "Steering", "kind": "steering", "chair_id": e.apr.member}, 201)
	path := "/api/v1/testing/cycles/" + id
	advisory := map[string]any{"program": second, "mandatory": false, "signer": e.ref2.member, "cycle": id}
	plan := map[string]any{"targets": []any{map[string]any{"program": first, "mandatory": true, "cycle": id, "signer": e.ref.member}, advisory}, "final_body": body["id"]}
	e.qa.do("PUT", path+"/acceptance-plan", plan, 422)
	delete(advisory, "cycle")
	e.qa.do("PUT", path+"/acceptance-plan", plan, 204)
	ctx := context.Background()
	if _, err := testDB.Owner.Exec(ctx, `insert into delegations(tenant_id,from_member_id,to_member_id,valid_from,valid_to) values($1,$2,$3,now()-interval '1 day',now()+interval '1 day')`, e.tenantID, e.ref.member, e.pm.member); err != nil {
		e.t.Fatal(err)
	}
	e.qa.do("POST", path+"/acceptance", nil, 200)
	sign(e.pm)
	var recorded bool
	if err := testDB.Owner.QueryRow(ctx, `select exists(select from approval_steps where tenant_id=$1 and approver_member_id=$2 and decided_by=$3 and decision='approved')`, e.tenantID, e.ref.member, e.pm.member).Scan(&recorded); err != nil || !recorded {
		e.t.Fatal(err, recorded)
	}
	gate("fail")
	sign(e.apr)
	gate("pass")
}

func failedBusinessCase(t *testing.T) (*tracEnv, string, string, string, string, string) {
	e := newTracEnv(t)
	const base = "/api/v1/testing"
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini", "code": "ORD"}, 201)
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Ordini", "template": "mixed"}, 201)["key"]
	epic := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "epic", "title": "Ordini"}, 201)
	story := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Ordini", "parent": epic["key"]}, 201)
	if _, err := testDB.Owner.Exec(context.Background(), `update elements set parent_id=(select id from elements where ref=$1 and tenant_id=$3) where ref=$2 and tenant_id=$3`, project, epic["key"], e.tenantID); err != nil {
		t.Fatal(err)
	}

	cfg := e.admin.do("GET", "/api/v1/org/programs/configuration", nil, 200)
	app := cfg["applications"].([]any)[0].(map[string]any)["id"]
	team := cfg["teams"].([]any)[0].(map[string]any)["id"]
	input := map[string]any{"name": "Digital", "owner": e.pm.member, "mode": "summary", "reason": "Configurazione iniziale",
		"assignments":  []any{map[string]any{"member": e.ref.member, "duty": "test"}, map[string]any{"member": e.ref2.member, "duty": "test"}, map[string]any{"member": e.qa.member, "duty": "delivery"}},
		"applications": []any{map[string]any{"id": app, "team": team}}}
	program := e.admin.do("POST", "/api/v1/org/programs/configuration", input, 200)["id"]
	c := e.qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "Bonifico", "verifies": []any{story["key"]}, "steps": []any{map[string]any{"action": "Fai", "expected": "Succede"}}}, 201)
	id := e.qa.do("POST", base+"/cycles", map[string]any{"name": "Portale", "environment": "UAT", "application": "ORD", "version": "1.0", "kind": "acceptance", "project": project}, 201)["id"].(string)
	cycle := base + "/cycles/" + id
	e.qa.do("POST", cycle+"/items", map[string]any{"cases": []any{c["key"]}, "assignee": e.ref.member}, 200)
	cy := e.qa.do("GET", cycle, nil, 200)
	item := cy["items"].([]any)[0].(map[string]any)["id"].(string)
	path := cycle + "/acceptance-plan"
	e.qa.do("PUT", path, map[string]any{"days": 10, "targets": []any{map[string]any{"program": program, "mandatory": true, "cycle": id, "signer": e.ref2.member}}}, 204)
	start := base + "/items/" + item + "/runs"
	e.tester.do("POST", start, nil, 403)
	overview := requireSQLDocument[programs.OverviewView](t, e.ref.doRaw("GET", "/api/v1/org/programs", nil))
	if len(overview.Tasks) != 1 {
		t.Fatal("incarico mancante")
	}
	run := e.ref.do("POST", start, nil, 200)["id"].(string)
	route := base + "/runs/" + run
	e.ref.do("PUT", route+"/steps/1", map[string]any{"status": "failed", "actual": "Riscontro"}, 200)
	result := e.ref.do("POST", route+"/steps/1/bug", map[string]any{"title": "Data errata", "priority": "Alta", "severity": "medium"}, 201)
	e.ref.do("POST", route+"/finish", map[string]any{}, 200)
	if !strings.Contains(e.ref.doRaw("GET", "/api/v1/work/defects", nil).body, "Data errata") {
		t.Fatal("anomalia condivisa mancante")
	}
	return e, cycle, project.(string), story["key"].(string), start, result["steps"].([]any)[0].(map[string]any)["bug"].(map[string]any)["key"].(string)
}

func TestBusinessRunAndCondition(t *testing.T) {
	e, cycle, project, _, _, _ := failedBusinessCase(t)
	path := cycle + "/acceptance-plan"
	e.qa.do("POST", cycle+"/acceptance", nil, 422)
	defects := e.qa.do("GET", path, nil, 200)["defects"].([]any)
	if len(defects) != 1 {
		t.Fatal(defects)
	}
	reserve := map[string]any{"owner": e.qa.member, "verifier": e.ref.member, "defect": defects[0].(map[string]any)["id"], "rationale": "Impatto limitato", "workaround": "Stampa", "version": "1.1", "due": time.Now().AddDate(0, 0, 20).Format(time.DateOnly)}
	e.qa.do("POST", path+"/conditions", reserve, 422)
	reserve["due"] = time.Now().AddDate(0, 0, 5).Format(time.DateOnly)
	e.qa.do("POST", path+"/conditions", reserve, 204)
	e.qa.do("POST", cycle+"/acceptance", nil, 200)
	inbox := e.ref2.do("GET", "/api/v1/approvals/inbox", nil, 200)["items"].([]any)
	decision := "/api/v1/approvals/steps/" + inbox[0].(map[string]any)["step_id"].(string)
	if !strings.Contains(e.ref2.doRaw("GET", decision+"/signature", nil).body, "Impatto limitato") {
		t.Fatal("riserva mancante")
	}
	e.ref2.do("POST", decision+"/decision", map[string]any{"decision": "approved"}, 204)
	requireSQLDocument[testmgmt.AcceptancePlanView](t, e.qa.doRaw("GET", path, nil))
	overview := requireSQLDocument[programs.OverviewView](t, e.ref.doRaw("GET", "/api/v1/org/programs", nil))
	if len(overview.Conditions) != 1 {
		t.Fatal("riserva non assegnata")
	}
	if tag, err := testDB.Owner.Exec(context.Background(), `update elements e set state_id=(select id from options where tenant_id=$1 and name='Chiuso' and category='done' limit 1) where e.tenant_id=$1 and e.ref=$2`, e.tenantID, project); err != nil || tag.RowsAffected() != 1 {
		t.Fatal(err)
	}
	if len(e.ref.do("GET", "/api/v1/org/programs", nil, 200)["conditions"].([]any)) != 1 {
		t.Fatal("riserva persa dopo la chiusura del progetto")
	}
	checkConditionNotices(t, e)
	reserve["rationale"] = "Proroga concordata"
	e.qa.do("POST", path+"/conditions", reserve, 204)
	if e.qa.do("GET", cycle, nil, 200)["acceptance"].(map[string]any)["status"] != "none" {
		t.Fatal("la proroga deve richiedere una nuova firma")
	}
	e.qa.do("POST", cycle+"/acceptance", nil, 200)
	original := e.ref2.doRaw("GET", decision+"/signature", nil)
	if original.status != 200 || !strings.Contains(original.body, "Impatto limitato") || strings.Contains(original.body, "Proroga concordata") {
		t.Fatal(original)
	}

}

func TestProgramGroupRevocation(t *testing.T) {
	e := newTracEnv(t)
	const groups = "/api/v1/admin/groups"
	const programs = "/api/v1/org/programs"
	group := e.admin.do("POST", groups, map[string]any{"name": "Canali"}, 201)["id"].(string)
	e.admin.do("POST", groups+"/"+group+"/members", map[string]any{"member_id": e.apr.member}, 204)
	create := func(name string, member map[string]any) string {
		return e.admin.do("POST", programs+"/configuration", map[string]any{"name": name, "owner": e.pm.member, "mode": "restricted", "reason": "Configurazione", "assignments": []any{member}}, 200)["id"].(string)
	}
	first := create("Digital", map[string]any{"group": group, "duty": "read"})
	other := create("Retail", map[string]any{"member": e.apr.member, "duty": "read"})
	key := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Titolo unico", "template": "mixed"}, 201)["key"].(string)
	share := func(participants []string) {
		e.admin.do("POST", programs+"/items", map[string]any{"ref": key, "program": first, "participants": participants, "reason": "Progetto condiviso"}, 204)
	}
	share([]string{other})
	visible := func(program string, count int) {
		r := e.apr.doRaw("GET", programs+"/items?program="+program, nil)
		if r.status != 200 || strings.Count(r.body, "Titolo unico") != count {
			t.Fatal(r)
		}
	}
	visible("", 1)
	visible(first, 1)
	scoped := func(program string, count int) {
		for _, path := range []string{"/api/v1/projects?program=", "/api/v1/elements?type=project&program="} {
			r := e.apr.doRaw("GET", path+program, nil)
			if r.status != 200 || strings.Count(r.body, "Titolo unico") != count {
				t.Fatal(path, r)
			}
		}
	}
	scoped(first, 1)
	scoped(other, 1)
	visible(other, 1)
	e.admin.do("DELETE", groups+"/"+group+"/members/"+e.apr.member, nil, 204)
	visible(first, 0)
	scoped(first, 0)
	scoped(other, 1)
	visible("", 1)
	e.apr.do("GET", "/api/v1/elements/"+key, nil, 200)
	share(nil)
	scoped(other, 0)
	visible("", 0)
	e.apr.do("GET", "/api/v1/elements/"+key, nil, 404)
}

func checkConditionNotices(t *testing.T, e *tracEnv) {
	t.Helper()
	ctx := context.Background()
	err := testDB.InTenant(ctx, e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var due time.Time
		if err := tx.QueryRow(ctx, "select due_on from acceptance_conditions limit 1").Scan(&due); err != nil {
			return err
		}
		for _, check := range []struct{ offset, want int }{{-8, 0}, {-7, 1}, {-5, 0}, {0, 1}, {0, 0}, {1, 1}, {2, 0}} {
			got, err := testmgmt.CheckConditions(ctx, tx, due.AddDate(0, 0, check.offset))
			if err != nil {
				return err
			}
			if got != check.want {
				t.Errorf("day %d: got %d reminders", check.offset, got)
			}
		}
		var late int
		if err := tx.QueryRow(ctx, "select count(*) from notifications where kind='program' and payload->>'condition'='late' and member_id=$1", e.pm.member).Scan(&late); err != nil {
			return err
		}
		if late != 1 {
			t.Errorf("escalations %d", late)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestSharedDefectTwoCases(t *testing.T) {
	e, cycle, _, story, first, bug := failedBusinessCase(t)
	const base = "/api/v1/testing"
	c := e.qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "Ricevuta", "verifies": []any{story}, "steps": []any{map[string]any{"action": "Aprire", "expected": "Data"}}}, 201)
	e.qa.do("POST", cycle+"/items", map[string]any{"cases": []any{c["key"]}, "assignee": e.ref2.member}, 200)
	tasks := e.ref2.do("GET", "/api/v1/org/programs", nil, 200)["tasks"].([]any)
	second := base + "/items/" + tasks[0].(map[string]any)["id"].(string) + "/runs"
	route := base + "/runs/" + e.ref2.do("POST", second, nil, 200)["id"].(string)
	e.ref2.do("PUT", route+"/steps/1", map[string]any{"status": "failed", "actual": "Data errata"}, 200)
	e.qa.do("PUT", route+"/steps/1/bug", map[string]any{"bug": bug}, 200)
	e.ref2.do("POST", route+"/finish", map[string]any{}, 200)
	plan := e.qa.do("GET", cycle+"/acceptance-plan", nil, 200)
	if len(plan["defects"].([]any)) != 1 || len(e.qa.do("GET", cycle, nil, 200)["items"].([]any)) != 2 {
		t.Fatal("conteggi non coerenti")
	}
	const path = "/api/v1/work/defects"
	id := e.qa.do("GET", "/api/v1/elements/"+bug, nil, 200)["element"].(map[string]any)["id"].(string)
	update := func(u *user, action string, rev, status int) {
		u.do("POST", path+"/"+id+"/updates", map[string]any{"revision": rev, "action": action, "message": "Verifica", "version": "1.0", "environment": "UAT"}, status)
	}
	for i, stage := range []string{"analysis", "fixing", "ready", "available"} {
		update(e.qa, stage, i+1, 204)
	}
	pass := func(u *user, start string, rev int) {
		update(u, "verified", rev, 422)
		r := base + "/runs/" + u.do("POST", start, nil, 200)["id"].(string)
		u.do("PUT", r+"/steps/1", map[string]any{"status": "passed"}, 200)
		u.do("POST", r+"/finish", map[string]any{}, 200)
		update(u, "verified", rev, 204)
	}
	pass(e.ref, first, 5)
	if !strings.Contains(e.ref.doRaw("GET", path, nil).body, `"stage":"available"`) {
		t.Fatal("verifica anticipata")
	}
	pass(e.ref2, second, 6)
	if !strings.Contains(e.ref.doRaw("GET", path, nil).body, `"stage":"verified"`) {
		t.Fatal("verifica mancante")
	}
}
