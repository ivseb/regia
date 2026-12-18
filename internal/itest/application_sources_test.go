//go:build devtools

package itest

import "testing"

func TestApplicationSourcePolicy(t *testing.T) {
	e := newGHEnv(t)
	integration, _ := e.setup()
	admin := e.admin
	admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": true, "discovery": true, "devsecops": true}}, 200)
	repos := e.repos(integration)
	repo := repos["esempio/ordini-api"]
	app := repo["application"].(map[string]any)["id"].(string)
	url := "/api/v1/devsecops/elements/" + app + "/sources"
	item := func(res map[string]any) map[string]any { return res["items"].([]any)[0].(map[string]any) }
	in := map[string]any{"repository": repo["id"], "branch": "release/next", "enabled": true, "reason": "Verifica del ramo della simulazione"}
	if item(admin.do("GET", url, nil, 200))["enabled"] != false {
		t.Fatal("unexpected consent")
	}
	admin.do("PUT", url, map[string]any{}, 422)
	admin.do("PUT", url, map[string]any{"reason": in["reason"]}, 422)
	admin.do("PUT", url, map[string]any{"repository": repo["id"], "reason": "short"}, 422)
	first := item(admin.do("PUT", url, in, 200))
	if first["branch"] != "release/next" || first["enabled"] != true {
		t.Fatal(first)
	}
	admin.do("PUT", url, in, 409)
	in["revision"] = first["revision"]
	in["branch"] = "../release"
	admin.do("PUT", url, in, 422)
	in["branch"] = "main"
	createPlainMember(t, e).do("PUT", url, in, 404)
	admin.do("PUT", url, in, 200)
	other := repos["esempio/pagamenti-api"]["application"].(map[string]any)["id"].(string)
	admin.do("PUT", ghAPI+"/integrations/"+integration+"/repositories/"+repo["id"].(string), map[string]any{"application_id": other, "status": "confirmed"}, 200)
	res := admin.do("GET", "/api/v1/devsecops/elements/"+other+"/sources", nil, 200)
	for _, x := range res["items"].([]any) {
		s := x.(map[string]any)
		if s["branch"] != "" || s["enabled"] != false {
			t.Fatal(s)
		}
	}
}

func TestDiscoveryUsesGitHubIntegration(t *testing.T) {
	e := newGHEnv(t)
	i, _ := e.setup()
	a := e.admin
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": true, "discovery": true, "devsecops": true}}, 200)
	provider := a.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Context test"}, 201)
	a.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": provider["id"], "model": "fake-deep"}}, 200)
	const repository = "esempio/ordini-api"
	repo := e.repos(i)[repository]
	app := repo["application"].(map[string]any)["id"].(string)
	url := "/api/v1/devsecops/elements/" + app + "/sources"
	const branch = "release/next"
	const code = "package orders\nfunc ApplyOrders() {}"
	sha := e.fg.SetFile(repository, branch, "orders.go", []byte(code))
	e.fg.SetFile(repository, "main", "orders.go", []byte("package obsolete"))
	c := map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Orders", "text": "Analizzare ordini e correzioni"}
	key := a.do("POST", "/api/v1/discovery", c, 200)["id"].(string)
	path := "/api/v1/discovery/" + key + "/assist"
	in := map[string]any{"tenant": e.ten.TenantID, "action": "file", "rev": 1, "private": true, "id": "orders.go", "project": repository}
	a.do("POST", path, in, 403)
	config := map[string]any{"repository": repo["id"], "branch": branch, "enabled": true, "reason": "Verifica del ramo della simulazione"}
	first := a.do("PUT", url, config, 200)["items"].([]any)[0].(map[string]any)
	out := a.do("POST", path, in, 200)
	if out["file"] != code || out["commit"] != sha {
		t.Fatal(out)
	}
	preview := map[string]any{"tenant": e.ten.TenantID, "action": "explore", "rev": 1, "private": true, "kind": "auto", "mapping": map[string]any{"repo": "@auto", "focus": "ApplyOrders in orders.go"}}
	evidence := a.do("POST", path, preview, 200)["evidence"].(map[string]any)
	files, ok := evidence["files"].([]any)
	if !ok || len(files) != 1 || files[0].(map[string]any)["commit"] != sha {
		t.Fatal(evidence)
	}
	config["revision"] = first["revision"]
	config["enabled"] = false
	a.do("PUT", url, config, 200)
	a.do("POST", path, in, 403)
}
