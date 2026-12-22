//go:build devtools

package itest

import (
	"strings"
	"testing"
)

func TestScopeFocusLists(t *testing.T) {
	e := newTracEnv(t)
	const path = "/api/v1/org/programs"
	const settings = path + "/configuration"
	admin := e.admin
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione canali"}, 201)
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Pagamenti"}, 201)
	admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Applicazione canali", "code": "APP"}, 201)
	cfg := admin.do("GET", settings, nil, 200)
	app := cfg["applications"].([]any)[0].(map[string]any)["id"]
	var team, space string
	for _, v := range cfg["teams"].([]any) {
		x := v.(map[string]any)
		if x["name"] == "Web" {
			team = x["id"].(string)
		}
	}
	for _, v := range cfg["spaces"].([]any) {
		x := v.(map[string]any)
		if x["name"] == "Documentazione canali" {
			space = x["id"].(string)
		}
	}
	input := map[string]any{"name": "Canali", "assignments": []any{map[string]any{"member": e.qa.member, "duty": "test"}}, "owner": e.pm.member, "mode": "restricted", "reason": "Configurazione", "spaces": []string{space}, "applications": []any{map[string]any{"id": app, "team": team}}}
	a := admin.do("POST", settings, input, 200)["id"].(string)
	other := admin.do("POST", settings, map[string]any{"name": "Altra", "owner": e.qa.member, "mode": "restricted", "reason": "Configurazione"}, 200)["id"].(string)
	create := func(title string) string {
		return admin.do("POST", "/api/v1/projects", map[string]any{"title": title, "template": "mixed"}, 201)["key"].(string)
	}
	key := create("Progetto canali")
	create("Progetto indipendente")
	admin.do("POST", path+"/items", map[string]any{"program": a, "ref": key, "reason": "Prova"}, 204)
	admin.do("POST", "/api/v1/work/spaces/WEB/items", map[string]any{"type": "epic", "title": "Lavoro canali"}, 201)
	e.qa.do("POST", "/api/v1/testing/cycles", map[string]any{"name": "Collaudo canali", "application": "APP", "version": "1.0", "kind": "acceptance", "project": key}, 201)
	for _, sample := range []struct{ path, text string }{
		{"projects", "Progetto canali"}, {"projects/portfolio", "Progetto canali"}, {"kb/home", "Documentazione canali"}, {"elements?q=canali&", "Progetto canali"}, {"work/spaces", "Web"}, {"kb/spaces", "Documentazione canali"},
		{"architecture/applications", "Applicazione canali"}, {"testing/cycles", "Collaudo canali"}, {"work/spaces/WEB/backlog", "Lavoro canali"},
	} {
		sep := "?"
		if strings.Contains(sample.path, "?") {
			sep = ""
		}
		for _, program := range []string{a, other, "", "invalid"} {
			res := admin.doRaw("GET", "/api/v1/"+sample.path+sep+"scope_id="+program, nil)
			if res.status != 200 || strings.Contains(res.body, sample.text) != (program == a || program == "") {
				t.Fatalf("%s program=%s %d %.240s", sample.path, program, res.status, res.body)
			}
		}
	}
	e.admin.do("GET", "/api/v1/elements/"+key+"?scope_id="+other, nil, 200)
	for _, item := range []struct {
		u       *user
		visible bool
	}{{e.pm, true}, {e.ref2, false}} {
		r := item.u.doRaw("GET", "/api/v1/kb/spaces?scope_id="+a, nil)
		if r.status != 200 || strings.Contains(r.body, "Documentazione canali") != item.visible {
			t.Fatal(r.status, r.body)
		}
	}
}
