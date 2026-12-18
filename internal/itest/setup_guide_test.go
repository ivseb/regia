//go:build devtools

package itest

import (
	"context"
	"errors"
	"testing"

	"regia/internal/api"
	"regia/internal/platform/tenant"
)

func TestSetupGuide(t *testing.T) {
	a := newAdminEnv(t)
	ownerUser := a.createMember("responsabile", "editor")
	other := a.createMember("collega", "editor")
	const guide = "/api/v1/setup/guida"
	const tasks = "/api/v1/setup/assignments"
	ownerUser.do("GET", guide, nil, 403)
	draft := a.admin.do("GET", guide, nil, 200)
	if draft["revision"] != float64(0) {
		t.Fatal(draft)
	}
	plan := draft["plan"].(map[string]any)
	put := map[string]any{"revision": 0, "plan": plan}
	plan["modules"] = []string{"continuity"}
	a.admin.do("PUT", guide, put, 422)
	plan["modules"] = []string{"architecture", "continuity"}
	plan["step"] = 4
	ownerUser.do("PUT", guide, put, 403)
	if out := a.admin.do("PUT", guide, put, 200); out["revision"] != float64(1) {
		t.Fatal(out)
	}
	a.admin.do("PUT", guide, put, 422)
	if got := a.admin.do("GET", guide, nil, 200)["plan"].(map[string]any)["step"]; got != float64(4) {
		t.Fatal(got)
	}
	b := newAdminEnv(t)
	if b.admin.do("GET", guide, nil, 200)["revision"] != float64(0) {
		t.Fatal("bozza di un'altra organizzazione")
	}
	owner := a.admin.do("POST", "/api/v1/config-owners", map[string]any{"member_id": ownerUser.member, "area": "processes"}, 201)["id"].(string)
	change := func(u *user, state string, rev, status int) {
		u.do("POST", tasks, map[string]any{"owner": owner, "state": state, "revision": rev}, status)
	}
	change(ownerUser, "open", 0, 403)
	change(a.admin, "open", 0, 200)
	change(b.admin, "open", 0, 422)
	if got := other.do("GET", tasks, nil, 200)["items"].([]any); len(got) != 0 {
		t.Fatal(got)
	}
	if got := ownerUser.do("GET", tasks, nil, 200)["items"].([]any); len(got) != 1 {
		t.Fatal(got)
	}
	change(other, "review", 1, 422)
	change(ownerUser, "done", 1, 403)
	change(ownerUser, "review", 1, 200)
	change(a.admin, "done", 1, 422)
	change(a.admin, "done", 2, 200)
	change(a.admin, "open", 3, 200)
	change(a.admin, "review", 4, 200) // chi amministra può tutto, anche per un incarico non suo
	change(ownerUser, "cancel", 5, 403)
	change(a.admin, "cancel", 4, 422)
	change(a.admin, "cancel", 5, 200)
	if got := ownerUser.do("GET", tasks, nil, 200)["items"].([]any); len(got) != 0 {
		t.Fatal(got)
	}
	// Ritirare la verifica lascia in vigore la delega.
	change(a.admin, "open", 0, 200)
	a.admin.do("DELETE", "/api/v1/config-owners/"+owner, nil, 204)
	change(ownerUser, "review", 1, 422)
	if got := a.admin.do("GET", tasks, nil, 200)["items"].([]any); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestSetupInstanceAlreadyConfigured(t *testing.T) {
	d := needDB(t)
	newTenant(t, d)
	ctx := context.Background()
	if setup, err := api.PrepareInitialSetup(ctx, d, t.TempDir()); err != nil || setup != nil {
		t.Fatalf("setup riaperto: %v", err)
	}
	_, err := tenant.Create(ctx, d, tenant.CreateInput{FirstInstance: true, Slug: "second", Name: "Seconda", AdminEmail: "x@example.test", AdminPassword: testPassword})
	if !errors.Is(err, tenant.ErrInitialized) {
		t.Fatal(err)
	}
}

func TestSetupStaging(t *testing.T) {
	a := newAdminEnv(t)
	const guide = "/api/v1/setup/guida"
	const run = "/api/v1/setup/test-run"
	a.admin.do("PUT", guide, map[string]any{"revision": 0, "plan": a.admin.do("GET", guide, nil, 200)["plan"]}, 200)
	req := map[string]any{"revision": 1}
	if a.admin.do("POST", run, req, 200)["ready"] != false {
		t.Fatal("nessun collega")
	}
	user := a.createMember("autore", "editor")
	sp := a.createMember("sponsor", "editor")
	user.do("POST", run, req, 403)
	req["requester"] = user.member
	req["sponsor"] = sp.member
	var n int
	count := func() int {
		if err := needDB(t).Owner.QueryRow(context.Background(), "select count(*) from elements where tenant_id=$1", a.ten.TenantID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if _, err := needDB(t).Owner.Exec(context.Background(), "insert into org_units(tenant_id,name) values($1,'Vendite')", a.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	before := count()
	routes := func() map[int]string {
		out := a.admin.do("POST", run, req, 200)
		statuses := map[int]string{}
		for _, raw := range out["checks"].([]any) {
			c := raw.(map[string]any)
			if c["key"] == "route" {
				statuses[int(c["amount"].(float64))] = c["status"].(string)
			}
		}
		if len(statuses) != 3 {
			t.Fatalf("iter mancanti: %v", out)
		}
		if count() != before {
			t.Fatal("prova persistita")
		}
		return statuses
	}
	if r := routes(); r[40000] != "ok" || r[80000] != "blocked" {
		t.Fatalf("PMO solo amministrativo: %v", r)
	}
	pmo := a.createMember("pmo", "editor")
	a.admin.do("POST", "/api/v1/admin/groups/"+a.groupID("PMO")+"/members", map[string]string{"member_id": pmo.member}, 204)
	if r := routes(); r[80000] != "ok" || r[300000] != "blocked" {
		t.Fatalf("quorum solo amministrativo: %v", r)
	}
}

func TestSetupAllModules(t *testing.T) {
	a := newAdminEnv(t)
	const guide = "/api/v1/setup/guida"
	plan := a.admin.do("GET", guide, nil, 200)["plan"].(map[string]any)
	a.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true}}, 200)
	plan["modules"] = []string{"discovery", "demand", "projects", "work", "knowledge", "architecture", "grc", "devsecops", "testing", "continuity"}
	plan["access"] = "scim"
	a.admin.do("PUT", guide, map[string]any{"revision": 0, "plan": plan}, 200)
	out := a.admin.do("POST", "/api/v1/setup/test-run", map[string]any{"revision": 1}, 200)
	if out["ready"] != false {
		t.Fatal("mancano le responsabilità")
	}
	seen := map[string]bool{}
	for _, raw := range out["checks"].([]any) {
		seen[raw.(map[string]any)["key"].(string)] = true
	}
	for _, k := range []string{"discoveryCreators", "teamReady", "documents", "apps", "framework", "connector", "project", "sync"} {
		if !seen[k] {
			t.Errorf("verifica mancante: %s", k)
		}
	}
}

func TestSetupGroupAssignment(t *testing.T) {
	a := newAdminEnv(t)
	colleague := a.createMember("gruppo", "editor")
	group := a.groupID("PMO")
	const tasks = "/api/v1/setup/assignments"
	owner := a.admin.do("POST", "/api/v1/config-owners", map[string]any{"group_id": group, "area": "approvals"}, 201)["id"].(string)
	a.admin.do("POST", tasks, map[string]any{"owner": owner, "state": "open"}, 200)
	base := "/api/v1/admin/groups/" + group + "/members"
	a.admin.do("POST", base, map[string]string{"member_id": colleague.member}, 204)
	if len(colleague.do("GET", tasks, nil, 200)["items"].([]any)) != 1 {
		t.Fatal("manca l'incarico del gruppo")
	}
	a.admin.do("DELETE", base+"/"+colleague.member, nil, 204)
	colleague.do("POST", tasks, map[string]any{"owner": owner, "state": "review", "revision": 1}, 422)
	if len(colleague.do("GET", tasks, nil, 200)["items"].([]any)) != 0 {
		t.Fatal("incarico ancora visibile")
	}
}
