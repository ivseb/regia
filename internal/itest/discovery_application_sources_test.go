//go:build devtools

package itest

import (
	"context"
	"regia/internal/platform/tenant"
	"testing"
)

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
	target := evidence["targets"].([]any)[0].(map[string]any)
	if ref, _ := target["catalog_application"].(string); ref == "" || target["application"] != app {
		t.Fatal("missing catalog binding")
	}
	files, ok := evidence["files"].([]any)
	if !ok || len(files) != 1 || files[0].(map[string]any)["commit"] != sha {
		t.Fatal(evidence)
	}
	config["revision"] = first["revision"]
	config["enabled"] = false
	a.do("PUT", url, config, 200)
	a.do("POST", path, in, 403)
}

func TestSourceReadersByMemberAndGroup(t *testing.T) {
	e := newGHEnv(t)
	i, _ := e.setup()
	a := e.admin
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": true, "discovery": true, "devsecops": true}}, 200)
	gid := a.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Analisti di prodotti"}, 201)["id"].(string)
	email := "reader@" + e.slug + ".test"
	_, err := tenant.AddMember(context.Background(), needDB(t), tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: "Analista interventi", Password: testPassword, Roles: []string{"editor"}, Groups: []string{"Analisti di prodotti"}})
	if err != nil {
		t.Fatal(err)
	}
	reader := login(t, e.base, email, testPassword)
	provider := a.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Test"}, 201)
	a.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": provider["id"], "model": "fake-deep"}}, 200)
	const repo = "esempio/ordini-api"
	r := e.repos(i)[repo]
	app := r["application"].(map[string]any)["id"].(string)
	url := "/api/v1/devsecops/elements/" + app + "/sources"
	e.fg.SetFile(repo, "main", "orders.go", []byte("package orders"))
	d := map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Orders", "text": "Regole sui resi"}
	path := "/api/v1/discovery/" + a.do("POST", "/api/v1/discovery", d, 200)["id"].(string)
	change := map[string]any{"tenant": e.ten.TenantID, "action": "invite", "rev": 1, "member": reader.member, "access": "read", "reason": "Prova di accesso"}
	a.do("POST", path, change, 200)
	read := map[string]any{"tenant": e.ten.TenantID, "action": "file", "rev": 2, "private": true, "id": "orders.go", "project": repo}
	cfg := map[string]any{"repository": r["id"], "enabled": true, "branch": "main", "reason": "Accesso degli analisti per la verifica"}
	save := func(kind, id string) {
		list := []map[string]string{}
		if id != "" {
			list = append(list, map[string]string{"kind": kind, "id": id})
		}
		cfg["readers"] = list
		out := a.do("PUT", url, cfg, 200)
		cfg["revision"] = out["items"].([]any)[0].(map[string]any)["revision"]
	}
	save("", "")
	reader.do("POST", path+"/assist", read, 403)
	save("member", reader.member)
	if reader.do("POST", path+"/assist", read, 200)["file"] != "package orders" {
		t.Fatal("missing code")
	}
	if reader.do("GET", url, nil, 200)["readers"] != nil {
		t.Fatal("reader directory exposed")
	}
	reader.do("PUT", url, cfg, 403)
	save("group", gid)
	reader.do("POST", path+"/assist", read, 200)
	mapping := map[string]any{"repo": repo, "focus": "orders.go"}
	preview := map[string]any{"tenant": e.ten.TenantID, "action": "explore", "rev": 2, "private": true, "kind": "auto", "mapping": mapping}
	out := reader.do("POST", path+"/assist", preview, 200)
	if out["evidence"].(map[string]any)["files"] == nil {
		t.Fatal("missing delegated evidence")
	}
	if reader.do("GET", path, nil, 200)["vulnerability_scope"] == false {
		mapping["scope"] = "vulnerability"
		reader.do("POST", path+"/assist", preview, 403)
		delete(mapping, "scope")
	}
	checkSourceProfile(t, e, path, gid, repo)
	read["rev"] = 3
	preview["rev"] = 3
	a.do("DELETE", "/api/v1/admin/groups/"+gid+"/members/"+reader.member, nil, 204)
	reader.do("POST", path+"/assist", read, 403)
	reader.do("POST", path+"/assist", preview, 403)
	if reader.do("GET", path, nil, 200)["repository"] != false {
		t.Fatal("stale grant")
	}
	a.do("POST", path+"/assist", read, 200)
	save("member", reader.member)
	cfg["enabled"] = false
	save("", "")
	cfg["enabled"] = true
	delete(cfg, "readers")
	a.do("PUT", url, cfg, 200)
	reader.do("POST", path+"/assist", read, 403)
	a.do("POST", path+"/assist", read, 200)
}

func checkSourceProfile(t *testing.T, e *ghEnv, path, gid, repo string) {
	t.Helper()
	email := "security@" + e.slug + ".test"
	_, err := tenant.AddMember(context.Background(), needDB(t), tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: "Security operations", Password: testPassword, Roles: []string{"security_ops", "editor"}, Groups: []string{"Analisti di prodotti"}})
	if err != nil {
		t.Fatal(err)
	}
	op := login(t, e.base, email, testPassword)
	e.admin.do("POST", path, map[string]any{"tenant": e.ten.TenantID, "action": "invite", "rev": 2, "member": op.member, "access": "read", "reason": "Prova di accesso"}, 200)
	scope := map[string]any{"scope": "group", "group_id": gid, "features": []string{}}
	e.admin.do("PUT", "/api/v1/tenant/cve-profile", scope, 200)
	view := op.do("GET", path, nil, 200)
	if view["production_scope"] != false || view["release_scope"] != false || view["repository"] != true || view["vulnerability_scope"] != true {
		t.Fatalf("production=%v release=%v repository=%v vulnerability=%v", view["production_scope"], view["release_scope"], view["repository"], view["vulnerability_scope"])
	}
	m := map[string]string{"repo": repo, "focus": "CVE, gate di rilascio, orders.go"}
	input := map[string]any{"tenant": e.ten.TenantID, "action": "explore", "rev": 3, "private": true, "kind": "auto", "mapping": m}
	facts := op.do("POST", path+"/assist", input, 200)["evidence"].(map[string]any)
	if facts["settings"].(map[string]any)["configured_gates"] != nil || facts["production"] != nil {
		t.Fatal("hidden release context")
	}
	for _, key := range []string{"release", "production"} {
		m["scope"] = key
		op.do("POST", path+"/assist", input, 403)
	}
	scope["features"] = []string{"inventory"}
	e.admin.do("PUT", "/api/v1/tenant/cve-profile", scope, 200)
	if op.do("GET", path, nil, 200)["production_scope"] != true {
		t.Fatal("missing inventory")
	}
}

func TestDiscoveryEffectiveConfiguration(t *testing.T) {
	e := newGHEnv(t)
	a := e.admin
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true, "devsecops": true}}, 200)
	provider := a.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Settings"}, 201)
	a.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": provider["id"], "model": "fake-deep"}}, 200)
	d := map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Orders", "text": "Regole sui resi"}
	path := "/api/v1/discovery/" + a.do("POST", "/api/v1/discovery", d, 200)["id"].(string) + "/assist"
	m := map[string]any{"focus": "Resi"}
	preview := map[string]any{"tenant": e.ten.TenantID, "action": "explore", "rev": 1, "private": true, "kind": "auto", "mapping": m}
	read := func() map[string]any { return a.do("POST", path, preview, 200) }
	if read()["evidence"].(map[string]any)["settings"] != nil {
		t.Fatal("irrelevant settings")
	}
	m["focus"] = "Quali scadenze si applicano alle vulnerabilità? Quali gate di rilascio?"
	first := read()
	s := first["evidence"].(map[string]any)["settings"].(map[string]any)
	if s["vulnerabilities"].(map[string]any)["using_default"] != true || s["configured_gates"] == nil {
		t.Fatal(s)
	}
	const policy = "/api/v1/devsecops/vuln/config"
	p := a.do("GET", policy, nil, 200)["policy"].(map[string]any)
	p["dora_percent"] = 40
	a.do("PUT", policy+"/policy", p, 200)
	next := read()
	s = next["evidence"].(map[string]any)["settings"].(map[string]any)["vulnerabilities"].(map[string]any)
	if next["snapshot"] == first["snapshot"] || s["using_default"] != false || s["effective"].(map[string]any)["dora_percent"] != float64(40) || s["product_default"].(map[string]any)["dora_percent"] != float64(50) {
		t.Fatal(s)
	}
	if s["effective"].(map[string]any)["escalation"] != nil {
		t.Fatal("recipients exposed")
	}
	m["snapshot"] = first["snapshot"]
	preview["action"] = "ask"
	preview["text"] = m["focus"]
	preview["consent"] = true
	a.do("POST", path, preview, 409)
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"devsecops": false}}, 200)
	preview["action"] = "explore"
	if read()["evidence"].(map[string]any)["settings"] != nil {
		t.Fatal("disabled module")
	}
}

func TestDiscoveryUsesEnvironmentForGatesOnly(t *testing.T) {
	e := newGHEnv(t)
	a := e.admin
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true, "architecture": true, "devsecops": true}}, 200)
	provider := a.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Settings"}, 201)
	a.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": provider["id"], "model": "fake-deep"}}, 200)
	for _, item := range []map[string]string{{"name": "Regia", "code": "REGIA"}, {"name": "Portale sinistri · Collaudo aree", "code": "DCAUAT"}} {
		a.do("POST", "/api/v1/architecture/applications", item, 201)
	}
	d := map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Regia", "text": "Criteri di accettazione"}
	path := "/api/v1/discovery/" + a.do("POST", "/api/v1/discovery", d, 200)["id"].(string) + "/assist"
	m := map[string]any{"focus": "Per un rilascio, confronta i gate di Regia in collaudo e in prod."}
	input := map[string]any{"tenant": e.ten.TenantID, "action": "explore", "rev": 1, "private": true, "kind": "auto", "mapping": m}
	read := func() map[string]any { return a.do("POST", path, input, 200)["evidence"].(map[string]any) }
	ev := read()
	apps := ev["applications"].([]any)
	if len(apps) != 1 || apps[0].(map[string]any)["code"] != "REGIA" || ev["settings"].(map[string]any)["configured_gates"] == nil {
		t.Fatal(ev)
	}
	m["focus"] = "Quali regole valgono per DCAUAT in collaudo?"
	if len(read()["applications"].([]any)) != 2 {
		t.Fatal("explicit application ignored")
	}
}
