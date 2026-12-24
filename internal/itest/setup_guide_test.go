//go:build devtools

package itest

import (
	"context"
	"errors"
	"testing"

	"regia/internal/api"
	"regia/internal/platform/tenant"
)

func TestSetupAssignments(t *testing.T) {
	a := newAdminEnv(t)
	ownerUser := a.createMember("responsabile", "editor")
	other := a.createMember("collega", "editor")
	const tasks = "/api/v1/setup/assignments"
	b := newAdminEnv(t)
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
	const run = "/api/v1/setup/test-run"
	req := map[string]any{}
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
	// Finché la prova trova blocchi il passo resta da fare, e non si può mettere da parte.
	if st := setupStepOf(t, a.admin.do("GET", "/api/v1/setup", nil, 200), "trial"); st["done"] != false {
		t.Fatalf("prova con blocchi: %v", st)
	}
	a.admin.do("POST", "/api/v1/setup/steps/trial/reviewed", nil, 422)
}

func TestSetupAllModules(t *testing.T) {
	a := newAdminEnv(t)
	on := map[string]bool{}
	for _, k := range []string{"discovery", "demand", "projects", "work", "knowledge", "architecture", "grc", "devsecops", "testing", "continuity"} {
		on[k] = true
	}
	a.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": on}, 200)
	out := a.admin.do("POST", "/api/v1/setup/test-run", map[string]any{}, 200)
	if out["ready"] != false {
		t.Fatal("mancano le responsabilità")
	}
	seen := map[string]bool{}
	for _, raw := range out["checks"].([]any) {
		seen[raw.(map[string]any)["key"].(string)] = true
	}
	for _, k := range []string{"discoveryCreators", "teamReady", "documents", "apps", "framework", "connector", "project"} {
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

// Una prova riuscita chiude il passo «Prova» come fatto, non come messo da parte.
func TestSetupTrialPassed(t *testing.T) {
	a := newAdminEnv(t)
	if _, err := needDB(t).Owner.Exec(context.Background(), "insert into setup_reviewed_steps(tenant_id,step) values($1,'trial')", a.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	if st := setupStepOf(t, a.admin.do("GET", "/api/v1/setup", nil, 200), "trial"); st["done"] != true || st["skipped"] == true {
		t.Fatalf("prova riuscita: %v", st)
	}
}
