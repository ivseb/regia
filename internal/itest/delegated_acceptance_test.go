//go:build devtools

package itest

import (
	"strings"
	"testing"
)

func TestDelegatedAcceptance(t *testing.T) {
	e := newTracEnv(t)
	const path = "/api/v1/org/programs"
	const prepare = "/api/v1/testing/program-preparation"
	e.admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "App Mobile", "code": "MOB"}, 201)
	project := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Titolo interno", "template": "mixed"}, 201)
	cfg := e.admin.do("GET", path+"/configuration", nil, 200)
	app := cfg["applications"].([]any)[0].(map[string]any)["id"]
	team := cfg["teams"].([]any)[0].(map[string]any)["id"]
	input := map[string]any{"name": "Digital", "owner": e.pm.member, "mode": "summary", "reason": "Configurazione",
		"applications": []any{map[string]any{"id": app, "team": team, "planner": e.ref.member}},
		"assignments":  []any{map[string]any{"member": e.ref.member, "duty": "business"}, map[string]any{"member": e.ref2.member, "duty": "test"}}}
	program := e.admin.do("POST", path+"/configuration", input, 200)["id"]
	e.admin.do("POST", path+"/items", map[string]any{"ref": project["key"], "program": program, "headline": "App", "summary": "Nuova versione", "reason": "Prova"}, 204)
	if r := e.ref.doRaw("GET", prepare, nil); r.status != 200 || !strings.Contains(r.body, "Mobile") || strings.Contains(r.body, "Titolo interno") {
		t.Fatal(r)
	}
	draft := map[string]any{"program": program, "application": app, "project": project["id"], "tester": e.ref2.member, "version": "1.0", "environment": "UAT", "title": "Consultare la ricevuta", "steps": []any{map[string]any{"action": "Aprire", "expected": "Ricevuta"}}}
	e.ref2.do("POST", prepare, draft, 403)
	draft["project"] = app
	e.ref.do("POST", prepare, draft, 403)
	draft["project"] = project["id"]
	draft["tester"] = e.admin.member
	e.ref.do("POST", prepare, draft, 403)
	draft["tester"] = e.ref2.member
	id := e.ref.do("POST", prepare, draft, 201)["id"].(string)
	submit := prepare + "/" + id + "/submit"
	e.ref.do("POST", submit, nil, 422)
	e.ref.do("GET", "/api/v1/testing/cycles/"+id+"/acceptance-plan", nil, 403)
	task := e.ref2.do("GET", path, nil, 200)["tasks"].([]any)[0].(map[string]any)["id"].(string)
	run := e.ref2.do("POST", "/api/v1/testing/items/"+task+"/runs", nil, 200)["id"].(string)
	e.ref2.do("PUT", "/api/v1/testing/runs/"+run+"/steps/1", map[string]any{"status": "passed"}, 200)
	e.ref2.do("POST", "/api/v1/testing/runs/"+run+"/finish", map[string]any{}, 200)
	e.ref2.do("POST", submit, nil, 403)
	e.ref.do("POST", submit, nil, 204)
	draft["version"] = "1.1"
	draft["reuse"] = id
	e.ref.do("POST", prepare, draft, 201)
	if len(e.ref2.do("GET", path, nil, 200)["tasks"].([]any)) != 1 {
		t.Fatal("missing reused case")
	}
	input["id"] = program
	input["revision"] = 1
	input["assignments"] = input["assignments"].([]any)[1:]
	e.admin.do("POST", path+"/configuration", input, 200)
	e.ref.do("POST", prepare, draft, 403)
}
