//go:build devtools

package itest

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestWorkAreaVisibility(t *testing.T) {
	e := newTracEnv(t)
	const path = "/api/v1/work-areas"
	input := map[string]any{"name": "Digital", "owner": e.pm.member, "mode": "summary", "reason": "Configurazione iniziale",
		"assignments": []any{map[string]any{"member": e.tester.member, "duty": "read", "until": "2000-01-01"}}}
	e.ref.do("POST", path+"/configuration", input, 403)
	preview := e.admin.do("POST", path+"/configuration?preview=true", input, 200)
	if len(preview["after"].([]any)) != 1 {
		t.Fatal(preview)
	}
	if len(e.pm.do("GET", path, nil, 200)["areas"].([]any)) != 0 {
		t.Fatal("preview was persisted")
	}
	id := e.admin.do("POST", path+"/configuration", input, 200)["id"]
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Titolo privato", "template": "mixed"}, 201)
	key := project["key"].(string)
	e.admin.do("POST", path+"/items", map[string]any{"ref": key, "area": id, "headline": "Canali", "summary": "Nuova versione", "reason": "Condivisione"}, 204)
	e.pm.do("GET", "/api/v1/elements/"+key, nil, 200)
	e.tester.do("GET", "/api/v1/elements/"+key, nil, 404)
	e.ref2.do("GET", "/api/v1/elements/"+key, nil, 404)
	summary := e.ref2.doRaw("GET", path+"/items?area=all", nil)
	if !strings.Contains(summary.body, "Canali") || strings.Contains(summary.body, "Titolo privato") || strings.Contains(summary.body, key) {
		t.Fatal(summary.body)
	}
	input["id"] = id
	input["revision"] = 1
	input["mode"] = "restricted"
	e.admin.do("POST", path+"/configuration", input, 200)
	e.admin.do("POST", path+"/configuration", input, 409)
	if r := e.ref2.doRaw("GET", path+"/items?area=all", nil); r.status != 200 || strings.Contains(r.body, "Canali") {
		t.Fatal(r)
	}
}

func TestSharedDefect(t *testing.T) {
	e := newTracEnv(t)
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "App Mobile", "code": "MOB"}, 201)
	config := e.admin.do("GET", "/api/v1/work-areas/configuration", nil, 200)
	app := config["applications"].([]any)[0].(map[string]any)["id"]
	team := config["teams"].([]any)[0].(map[string]any)["id"]
	assignments := []any{map[string]any{"member": e.ref.member, "duty": "business"}, map[string]any{"member": e.qa.member, "duty": "delivery"}}
	input := map[string]any{"name": "Retail", "owner": e.pm.member, "mode": "summary", "reason": "Configurazione iniziale",
		"triage": team, "assignments": assignments, "applications": []any{map[string]any{"id": app}}}
	area := e.admin.do("POST", "/api/v1/work-areas/configuration", input, 200)["id"]
	const base = "/api/v1/work/defects"
	report := map[string]any{"area": area, "application": app, "request": "11111111-2222-4333-8444-555555555555",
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
	for _, u := range []*user{e.ref, e.qa, e.ref2} {
		res := u.doRaw("GET", base, nil)
		if res.status != 200 || strings.Contains(res.body, "Messaggio internal") != (u == e.qa) || strings.Contains(res.body, "Messaggio comment") != (u != e.ref2) {
			t.Fatal(res)
		}
	}
	e.ref.do("GET", "/api/v1/elements/"+id, nil, 404)
	e.ref2.do("GET", "/api/v1/elements/"+id, nil, 404)
	e.qa.do("GET", "/api/v1/elements/"+id, nil, 200)
	input["id"] = area
	input["revision"] = 1
	input["assignments"] = assignments[1:]
	e.admin.do("POST", "/api/v1/work-areas/configuration", input, 200)
	change(e.ref, "comment", 6, 404)
}

func TestAreaAcceptancePlan(t *testing.T) {
	e := newTracEnv(t)
	const base = "/api/v1/testing"
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini", "code": "ORD"}, 201)
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Ordini", "template": "mixed"}, 201)["key"]
	area := func(name string) any {
		return e.admin.do("POST", "/api/v1/work-areas/configuration", map[string]any{"name": name, "owner": e.pm.member, "mode": "summary", "reason": "Configurazione iniziale"}, 200)["id"]
	}
	first, second := area("Retail"), area("Digital")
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
	e.qa.do("GET", path, nil, 200)
	t2 := map[string]any{"area": second, "mandatory": true, "signer": e.ref2.member}
	plan := map[string]any{"targets": []any{map[string]any{"area": first, "mandatory": true, "cycle": a, "signer": e.ref.member}, t2}, "final_member": e.pm.member}
	e.qa.do("PUT", path, plan, 204)
	e.qa.do("PUT", path, plan, 409)
	e.qa.do("POST", base+"/cycles/"+a+"/acceptance", nil, 422)
	t2["cycle"] = b
	plan["revision"] = 1
	e.qa.do("PUT", path, plan, 204)
	e.qa.do("GET", base+"/cycles/"+b+"/acceptance-plan", nil, 200)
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
	sign(e.ref2)
	gate("fail")
	e.qa.do("POST", base+"/cycles/"+a+"/acceptance", nil, 200)
	sign(e.ref)
	gate("fail")
	sign(e.pm)
	gate("pass")
	c, d := makeCycle("Alfa"), makeCycle("Beta")
	plan = map[string]any{"targets": []any{map[string]any{"area": first, "mandatory": true, "cycle": c, "signer": e.ref.member}, map[string]any{"area": second, "mandatory": true, "signer": e.ref2.member}}}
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
}

func TestBusinessRunAndCondition(t *testing.T) {
	e := newTracEnv(t)
	const base = "/api/v1/testing"
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Ordini", "code": "ORD"}, 201)
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Ordini", "template": "mixed"}, 201)["key"]
	epic := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "epic", "title": "Ordini"}, 201)
	story := e.admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "story", "title": "Ordini", "parent": epic["key"]}, 201)
	if _, err := testDB.Owner.Exec(context.Background(), `update elements set parent_id=(select id from elements where ref=$1 and tenant_id=$3) where ref=$2 and tenant_id=$3`, project, epic["key"], e.tenantID); err != nil {
		t.Fatal(err)
	}

	cfg := e.admin.do("GET", "/api/v1/work-areas/configuration", nil, 200)
	app := cfg["applications"].([]any)[0].(map[string]any)["id"]
	team := cfg["teams"].([]any)[0].(map[string]any)["id"]
	input := map[string]any{"name": "Digital", "owner": e.pm.member, "mode": "summary", "reason": "Configurazione iniziale",
		"assignments":  []any{map[string]any{"member": e.ref.member, "duty": "test"}, map[string]any{"member": e.qa.member, "duty": "delivery"}},
		"applications": []any{map[string]any{"id": app, "team": team}}}
	area := e.admin.do("POST", "/api/v1/work-areas/configuration", input, 200)["id"]
	c := e.qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "Bonifico", "verifies": []any{story["key"]}, "steps": []any{map[string]any{"action": "Fai", "expected": "Succede"}}}, 201)
	id := e.qa.do("POST", base+"/cycles", map[string]any{"name": "Portale", "application": "ORD", "version": "1.0", "kind": "acceptance", "project": project}, 201)["id"].(string)
	cycle := base + "/cycles/" + id
	e.qa.do("POST", cycle+"/items", map[string]any{"cases": []any{c["key"]}, "assignee": e.ref.member}, 200)
	cy := e.qa.do("GET", cycle, nil, 200)
	item := cy["items"].([]any)[0].(map[string]any)["id"].(string)
	path := cycle + "/acceptance-plan"
	e.qa.do("PUT", path, map[string]any{"days": 10, "targets": []any{map[string]any{"area": area, "mandatory": true, "cycle": id, "signer": e.ref2.member}}}, 204)
	start := base + "/items/" + item + "/runs"
	e.tester.do("POST", start, nil, 403)
	if len(e.ref.do("GET", "/api/v1/work-areas", nil, 200)["tasks"].([]any)) != 1 {
		t.Fatal("incarico mancante")
	}
	run := e.ref.do("POST", start, nil, 200)["id"].(string)
	route := base + "/runs/" + run
	e.ref.do("PUT", route+"/steps/1", map[string]any{"status": "failed", "actual": "Riscontro"}, 200)
	e.ref.do("POST", route+"/steps/1/bug", map[string]any{"title": "Data errata", "priority": "Alta", "severity": "medium"}, 201)
	e.ref.do("POST", route+"/finish", map[string]any{}, 200)
	if !strings.Contains(e.ref.doRaw("GET", "/api/v1/work/defects", nil).body, "Data errata") {
		t.Fatal("anomalia condivisa mancante")
	}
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
	if len(e.ref.do("GET", "/api/v1/work-areas", nil, 200)["conditions"].([]any)) != 1 {
		t.Fatal("riserva non assegnata")
	}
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

func TestAreaGroupRevocation(t *testing.T) {
	e := newTracEnv(t)
	const groups = "/api/v1/admin/groups"
	const areas = "/api/v1/work-areas"
	parent := e.admin.do("POST", groups, map[string]any{"name": "Dipartimento"}, 201)["id"].(string)
	child := e.admin.do("POST", groups, map[string]any{"name": "Canali", "parent_id": parent}, 201)["id"].(string)
	e.admin.do("POST", groups+"/"+child+"/members", map[string]any{"member_id": e.apr.member}, 204)
	create := func(name string, member map[string]any) string {
		return e.admin.do("POST", areas+"/configuration", map[string]any{"name": name, "owner": e.pm.member, "mode": "restricted", "reason": "Configurazione", "assignments": []any{member}}, 200)["id"].(string)
	}
	first := create("Digital", map[string]any{"group": parent, "duty": "read"})
	other := create("Retail", map[string]any{"member": e.apr.member, "duty": "read"})
	key := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Titolo unico", "template": "mixed"}, 201)["key"].(string)
	share := func(participants []string) {
		e.admin.do("POST", areas+"/items", map[string]any{"ref": key, "area": first, "participants": participants, "reason": "Progetto condiviso"}, 204)
	}
	share([]string{other})
	visible := func(area string, count int) {
		r := e.apr.doRaw("GET", areas+"/items?area="+area, nil)
		if r.status != 200 || strings.Count(r.body, "Titolo unico") != count {
			t.Fatal(r)
		}
	}
	visible("", 1)
	visible(first, 1)
	visible(other, 1)
	e.admin.do("DELETE", groups+"/"+child+"/members/"+e.apr.member, nil, 204)
	visible(first, 0)
	visible("", 1)
	e.apr.do("GET", "/api/v1/elements/"+key, nil, 200)
	share(nil)
	visible("", 0)
	e.apr.do("GET", "/api/v1/elements/"+key, nil, 404)
}
