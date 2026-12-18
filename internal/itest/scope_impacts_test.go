//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Esclusioni e verifiche restano consultabili ma non sono voci da pianificare.
func TestPerimetroImpattiEProposte(t *testing.T) {
	e := newDpEnv(t, "pan")
	admin, sponsor := e.users["admin"], e.users["sponsor"]
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	move := func(u *user, ref, to, comment string, status int) map[string]any {
		t.Helper()
		return u.do("POST", "/api/v1/elements/"+ref+"/transitions", map[string]any{"to": to, "comment": comment}, status)
	}
	kinds := map[string]string{}
	ids := map[string]string{}
	keys := map[string]string{}

	inPortfolio := func(title string) (id, key string) {
		t.Helper()
		unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Unità " + title, "kind": "business_unit"}, http.StatusCreated)
		br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "description": "Un bisogno del business.",
			"sponsor_id": sponsor.member, "requesting_unit_id": unit["id"], "estimate_high_cents": 500_000,
			"fields": map[string]any{"obiettivi": "- Uno", "requisiti_business": "- Uno", "benefici_attesi": "Meno code", "perimetro_vincoli": "Nessuno"}}, http.StatusCreated)
		id, key = br["id"].(string), br["key"].(string)
		move(admin, id, "Candidata", "", http.StatusOK)
		move(admin, id, "In messa a punto", "", http.StatusOK)
		team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Canali", "lead_id": e.users["lead"].member}, http.StatusCreated)
		for _, code := range []string{"WEB", "APP", "CRM", "VER"} {
			app := admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": code, "code": code, "team_id": team["id"]}, http.StatusCreated)
			kind, days := "change", 5
			if code == "CRM" {
				kind, days = "none", 0
			}
			if code == "VER" {
				kind, days = "verify", 0
			}
			imp := admin.do("POST", "/api/v1/demand/requests/"+key+"/impacts", map[string]any{"application_id": app["id"], "change_kind": kind, "technical_note": "Valutazione del team", "estimate_effort_days": days}, http.StatusCreated)
			kinds[imp["key"].(string)] = kind
			ids[code] = imp["id"].(string)
			keys[code] = imp["key"].(string)
		}
		request := "/api/v1/demand/requests/" + key
		patch := func(code string, data map[string]any, status int) map[string]any {
			return admin.do("PATCH", "/api/v1/impacts/"+ids[code], data, status)
		}
		dep := func(code string) map[string]any { return map[string]any{"depends_on": []string{keys[code]}} }
		patch("APP", dep("CRM"), 422)
		patch("APP", dep("WEB"), 200)
		patch("WEB", dep("APP"), 422)
		patch("WEB", map[string]any{"change_kind": "none", "technical_note": "Ancora necessario per APP"}, 422)
		patch("APP", map[string]any{"change_kind": "verify", "technical_note": "  "}, 422)
		patch("VER", map[string]any{"change_kind": "pending"}, 200)
		result := admin.do("POST", "/api/v1/conditions/check", map[string]any{"condition": "impacts_to_estimate: 0", "element": key}, 200)
		if result["result"] != false {
			t.Fatal("un’area da valutare non può risultare stimata", result)
		}
		patch("VER", map[string]any{"change_kind": "verify", "technical_note": "Controllare le quietanze"}, 200)
		changed := patch("APP", map[string]any{"change_kind": "none", "technical_note": "Nessun intervento"}, 200)
		if changed["estimate_effort_days"] != nil || changed["estimate_cost_cents"] != nil || len(changed["depends_on"].([]any)) != 0 {
			t.Fatalf("valori operativi inattesi: %v", changed)
		}
		patch("APP", map[string]any{"change_kind": "change", "estimate_effort_days": 5}, 200)
		chk := admin.do("POST", "/api/v1/conditions/check", map[string]any{"condition": "impacts_to_estimate: 0", "element": key}, 200)
		if chk["result"] != true {
			t.Fatal(chk)
		}
		admin.do("POST", request+"/plan/auto", map[string]any{"from": "2027-01-11"}, 200)
		tasks := admin.do("GET", request+"/plan", nil, 200)["tasks"].([]any)
		if len(tasks) != 2 {
			t.Fatalf("attesi due interventi: %v", tasks)
		}
		for _, item := range tasks {
			task := obj(item)
			if task["start"] != "2027-01-11" || task["end"] != "2027-01-15" {
				t.Fatal(task)
			}
		}
		budgetApprovato(t, id)
		move(admin, id, "Verifica del budget", "", http.StatusOK)
		for _, it := range sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if obj(it)["element_key"] == key {
				sponsor.do("POST", "/api/v1/approvals/steps/"+obj(it)["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
			}
		}
		if s := state(t, admin, key); s != "In portafoglio" {
			t.Fatalf("%s dopo l'approvazione: %s", key, s)
		}
		return id, key
	}
	project := func(key string) map[string]any {
		t.Helper()
		return obj(admin.do("GET", "/api/v1/demand/requests/"+key+"/project", nil, http.StatusOK)["project"])
	}

	_, key := inPortfolio("Apertura conto online")
	p1 := project(key)
	plan := admin.do("GET", "/api/v1/projects/"+p1["key"].(string)+"/plan", nil, 200)
	count := 0
	for _, item := range plan["items"].([]any) {
		wp := obj(item)
		if wp["kind"] != "work_package" {
			continue
		}
		count++
		if kinds[obj(wp["impact"])["key"].(string)] != "change" {
			t.Fatalf("parte non operativa: %v", wp)
		}
	}
	if count != 2 {
		t.Fatalf("attese due parti, trovate %d", count)
	}
	const base = "/api/v1/architecture/diagrams"
	const a = "p-00000000-0000-4000-8000-000000000001"
	const b = "p-00000000-0000-4000-8000-000000000002"
	nodes := []any{map[string]any{"id": a, "title": "Sportello", "shape": "application"}, map[string]any{"id": b, "title": "Incasso", "shape": "application", "x": 220}}
	edge := map[string]any{"source": a, "target": b, "label": "Flusso"}
	d := admin.do("POST", base, map[string]any{"name": "Proposta", "ref": key, "layout": map[string]any{"nodes": nodes, "proposals": []any{edge}}}, 201)
	url := base + "/" + d["id"].(string)
	act := func(in map[string]any, status int) map[string]any {
		return admin.do("POST", url+"/actions", in, status)
	}
	if len(d["refs"].([]any)) != 1 {
		t.Fatal("manca il riferimento alla domanda iniziale")
	}
	act(map[string]any{"action": "unlink", "version": 1, "ref": key}, 200)
	act(map[string]any{"action": "link", "version": 1, "ref": key}, 200)
	linked := admin.do("GET", "/api/v1/architecture/related-diagrams/"+key, nil, 200)
	if len(linked["items"].([]any)) != 1 {
		t.Fatal(linked)
	}
	act(map[string]any{"action": "application", "version": 1, "node": a, "code": "SPORT"}, 200)
	act(map[string]any{"action": "application", "version": 1, "node": b, "code": "INC"}, 409)
	d = act(map[string]any{"action": "application", "version": 2, "node": b, "code": "INC"}, 200)
	if len(d["edges"].([]any)) != 0 {
		t.Fatal("relazione pubblicata prima della conferma")
	}
	d = act(map[string]any{"action": "relation", "version": 3, "edge": obj(d["layout"])["proposals"].([]any)[0], "relation": "calls_api"}, 200)
	if len(d["edges"].([]any)) != 1 || len(d["revisions"].([]any)) != 3 {
		t.Fatal(d)
	}
	d = act(map[string]any{"action": "restore", "version": 4, "revision": 1}, 200)
	if d["version"] != float64(5) || len(obj(d["layout"])["proposals"].([]any)) != 1 || len(d["refs"].([]any)) != 1 {
		t.Fatal(d)
	}
	admin.do("PUT", url, map[string]any{"version": 5, "layout": map[string]any{"proposals": []any{edge}}}, 422)
}
