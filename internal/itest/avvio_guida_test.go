package itest

import (
	"context"
	"errors"
	"regia/internal/api"
	"regia/internal/platform/tenant"
	"testing"
)

func TestAvvioGuida(t *testing.T) {
	a := newAdminEnv(t)
	ownerUser := a.createMember("responsabile", "editor")
	other := a.createMember("collega", "editor")
	const guide = "/api/v1/avvio/guida"
	const tasks = "/api/v1/avvio/incarichi"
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
	a.admin.do("DELETE", "/api/v1/config-owners/"+owner, nil, 204)
	change(ownerUser, "review", 4, 422)
	if got := a.admin.do("GET", tasks, nil, 200)["items"].([]any); len(got) != 0 {
		t.Fatal(got)
	}
}

func TestAvvioIstanzaGiaConfigurata(t *testing.T) {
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
