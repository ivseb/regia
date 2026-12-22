//go:build devtools

package itest

import (
	"context"
	"regia/internal/platform/tenant"
	"strings"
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
	turnOnDiscoveryModel(a)
	const repo = "esempio/ordini-api"
	r := e.repos(i)[repo]
	app := r["application"].(map[string]any)["id"].(string)
	url := "/api/v1/devsecops/elements/" + app + "/sources"
	e.fg.SetFile(repo, "main", "orders.go", []byte("package orders"))
	d := map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Orders", "text": "Regole sui resi"}
	path := "/api/v1/discovery/" + a.do("POST", "/api/v1/discovery", d, 200)["id"].(string)
	change := map[string]any{"tenant": e.ten.TenantID, "action": "invite", "rev": 1, "member": reader.member, "access": "edit", "reason": "Prova di accesso"}
	a.do("POST", path, change, 200)
	look := func(u *user, status int) map[string]any {
		t.Helper()
		return lookUp(t, u, path, e.ten.TenantID, repo, "Che cosa fanno gli orders?", status)
	}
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
	look(reader, 403)
	save("member", reader.member)
	if got := look(reader, 200); got["outcome"] != "partial" {
		t.Fatal("missing code", got)
	}
	if reader.do("GET", url, nil, 200)["readers"] != nil {
		t.Fatal("reader directory exposed")
	}
	reader.do("PUT", url, cfg, 403)
	save("group", gid)
	look(reader, 200)
	checkSourceProfile(t, e, path, gid, repo)
	a.do("DELETE", "/api/v1/admin/groups/"+gid+"/members/"+reader.member, nil, 204)
	look(reader, 403)
	if reader.do("GET", path, nil, 200)["repository"] != false {
		t.Fatal("stale grant")
	}
	look(a, 200)
	save("member", reader.member)
	cfg["enabled"] = false
	save("", "")
	cfg["enabled"] = true
	delete(cfg, "readers")
	a.do("PUT", url, cfg, 200)
	look(reader, 403)
	look(a, 200)
}

func checkSourceProfile(t *testing.T, e *ghEnv, path, gid, repo string) {
	t.Helper()
	email := "security@" + e.slug + ".test"
	_, err := tenant.AddMember(context.Background(), needDB(t), tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: "Security operations", Password: testPassword, Roles: []string{"security_ops", "editor"}, Groups: []string{"Analisti di prodotti"}})
	if err != nil {
		t.Fatal(err)
	}
	op := login(t, e.base, email, testPassword)
	e.admin.do("POST", path, map[string]any{"tenant": e.ten.TenantID, "action": "invite", "rev": e.admin.do("GET", path, nil, 200)["space"].(map[string]any)["rev"], "member": op.member, "access": "read", "reason": "Prova di accesso"}, 200)
	scope := map[string]any{"scope": "group", "group_id": gid, "features": []string{}}
	e.admin.do("PUT", "/api/v1/tenant/cve-profile", scope, 200)
	view := op.do("GET", path, nil, 200)
	if view["production"] != false || view["repository"] != true {
		t.Fatalf("production=%v repository=%v", view["production"], view["repository"])
	}
	const question = "Che cosa prevedono CVE e gate di rilascio?"
	if out := askedWithCompany(t, op, path, e.ten.TenantID, question); !strings.Contains(out, "using_default") || strings.Contains(out, "configured_gates") {
		t.Fatal("hidden release context", out)
	}
	scope["features"] = []string{"inventory"}
	e.admin.do("PUT", "/api/v1/tenant/cve-profile", scope, 200)
	if op.do("GET", path, nil, 200)["production"] != true {
		t.Fatal("missing inventory")
	}
}

func TestDiscoveryEffectiveConfiguration(t *testing.T) {
	e := newGHEnv(t)
	a := e.admin
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true, "devsecops": true}}, 200)
	turnOnDiscoveryModel(a)
	d := map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Orders", "text": "Regole sui resi"}
	path := "/api/v1/discovery/" + a.do("POST", "/api/v1/discovery", d, 200)["id"].(string)
	a.do("POST", path, map[string]any{"tenant": e.ten.TenantID, "rev": 1, "action": "source", "kind": "note", "title": "Resi", "text": "I resi passano dal magazzino", "consent": true}, 200)
	asked := func(q string) string { return askedWithCompany(t, a, path, e.ten.TenantID, q) }
	if strings.Contains(asked("Resi"), "using_default") {
		t.Fatal("irrelevant settings")
	}
	const question = "Quali scadenze si applicano alle vulnerabilità? Quali gate di rilascio?"
	if out := asked(question); !strings.Contains(out, `"using_default":true`) || !strings.Contains(out, "configured_gates") {
		t.Fatal(out)
	}
	const policy = "/api/v1/devsecops/vuln/config"
	p := a.do("GET", policy, nil, 200)["policy"].(map[string]any)
	p["dora_percent"] = 40
	a.do("PUT", policy+"/policy", p, 200)
	if out := asked(question); !strings.Contains(out, `"using_default":false`) || !strings.Contains(out, `"dora_percent":40`) || !strings.Contains(out, `"dora_percent":50`) || strings.Contains(out, "escalation") {
		t.Fatal(out)
	}
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"devsecops": false}}, 200)
	if strings.Contains(asked(question), "using_default") {
		t.Fatal("disabled module")
	}
}

func TestDiscoveryUsesEnvironmentForGatesOnly(t *testing.T) {
	e := newGHEnv(t)
	a := e.admin
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true, "architecture": true, "devsecops": true}}, 200)
	turnOnDiscoveryModel(a)
	for _, item := range []map[string]string{{"name": "Regia", "code": "REGIA"}, {"name": "Portale sinistri · Collaudo aree", "code": "DCAUAT"}} {
		a.do("POST", "/api/v1/architecture/applications", item, 201)
	}
	d := map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Regia", "text": "Criteri di accettazione"}
	path := "/api/v1/discovery/" + a.do("POST", "/api/v1/discovery", d, 200)["id"].(string)
	asked := func(q string) string { return askedWithCompany(t, a, path, e.ten.TenantID, q) }
	out := asked("Per un rilascio, confronta i gate di Regia in collaudo e in prod.")
	if !strings.Contains(out, "Applicazione del catalogo: REGIA") || strings.Contains(out, "Applicazione del catalogo: DCAUAT") || !strings.Contains(out, "configured_gates") {
		t.Fatal(out)
	}
	if out := asked("Quali regole valgono per DCAUAT in collaudo?"); !strings.Contains(out, "Applicazione del catalogo: DCAUAT") {
		t.Fatal("explicit application ignored", out)
	}
}
