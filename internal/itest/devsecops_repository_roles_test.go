//go:build devtools

package itest

import (
	"context"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/db"
	"strings"
	"testing"
	"time"

	"regia/internal/modules/devsecops/contract"
)

func TestRepositoryRoleSync(t *testing.T) {
	e := newGHEnv(t)
	i, _ := e.setup()
	a := e.admin
	const name = "esempio/ordini-api"
	repo := e.repos(i)[name]
	path := "/api/v1/devsecops/elements/" + repo["application"].(map[string]any)["id"].(string) + "/sources"
	tag := ghAPI + "/integrations/" + i + "/repositories/" + repo["id"].(string) + "/bare-tags"
	a.do("PUT", tag, map[string]any{"enabled": true}, 200)
	e.fg.AddTag(name, "v2.0.0", e.fg.AddCommit(name, "Release 2.0", "user", time.Now()))
	cfg := map[string]any{"repository": repo["id"], "role": "unknown", "reason": "Configurazione delle pipeline tecniche"}
	a.do("PUT", path, cfg, 422)
	cfg["role"] = "pipeline"
	cfg["documentation_checks"] = true
	a.do("PUT", path, cfg, 422)
	delete(cfg, "documentation_checks")
	for _, role := range []string{"pipeline", "library", "infrastructure", "documentation", "application"} {
		cfg["role"] = role
		out := a.do("PUT", path, cfg, 200)["items"].([]any)[0].(map[string]any)
		if out["role"] != role {
			t.Fatal(out)
		}
		cfg["revision"] = out["revision"]
		if role == "pipeline" || role == "documentation" {
			a.do("PUT", tag, map[string]any{"enabled": true}, 422)
			if e.repos(i)[name]["bare_tags"] != false {
				t.Fatal("unexpected bare tags")
			}
		}
		e.ing.take()
		run := e.sync(i, true)
		if run["status"] != "ok" && run["status"] != "partial" {
			t.Fatal(run)
		}
		verifyRoleSync(t, e.ing.take(), name, role)
	}
}

func verifyRoleSync(t *testing.T, calls []ingested, name, role string) {
	t.Helper()
	var versions, checks, deploys int
	for _, c := range calls {
		switch v := c.obj.(type) {
		case contract.Release:
			if v.Service.Repository != name {
				continue
			}
			versions++
			if role != "application" && (v.Environment != "" || v.ChangeNumber != "") {
				t.Fatalf("unexpected release association %s", role)
			}
		case contract.Deployment:
			if v.Service.Repository == name {
				deploys++
			}
		case contract.CheckRun:
			if v.Service.Repository == name {
				checks++
			}
		}
	}
	want := 3
	if role == "pipeline" || role == "documentation" {
		want = 0
	}
	if versions != want || (deploys > 0) != (role == "application") || (checks > 0) != (role != "documentation") {
		t.Fatalf("%s versions=%d checks=%d deployments=%d", role, versions, checks, deploys)
	}
	if role == "pipeline" && (countKind(calls, "sbom") != 2 || countKind(calls, "vulns") != 2) {
		t.Fatal("lost security assets")
	}
}

func TestRepositoryRoleAtMapping(t *testing.T) {
	e := newGHEnv(t)
	i, _ := e.setup()
	repos := e.repos(i)
	r := repos["esempio/strumenti-interni"]
	path := ghAPI + "/integrations/" + i + "/repositories/" + r["id"].(string)
	in := map[string]any{"status": "confirmed", "role": "pipeline", "application_id": repos["esempio/ordini-api"]["application"].(map[string]any)["id"]}
	e.admin.do("PUT", path, in, 422)
	in["reason"] = "Workflow di verifica della compilazione"
	out := e.admin.do("PUT", path, in, 200)
	if out["role"] != "pipeline" || out["versions"] != false {
		t.Fatal(out)
	}
	in["role"] = "application"
	e.admin.do("PUT", path, in, 422)
}

func TestRepositoryRoleHistoryAndDirectEvents(t *testing.T) {
	e := newGHEnv(t)
	i, _ := e.setup()
	d := needDB(t)
	ctx := context.Background()
	dso := devsecops.Register(engine.New(), nil)
	actor := engine.Actor{MemberID: e.admin.member, Permissions: []string{"*"}}
	repo := e.repos(i)["esempio/ordini-api"]
	app := repo["application"].(map[string]any)
	id := app["id"].(string)
	url := "/api/v1/devsecops/elements/" + id + "/sources"
	svc := contract.Service{Name: "ordini-api", Repository: "esempio/ordini-api", Application: "ORD", Provider: "github"}
	release := contract.Release{Service: svc, Version: "1.0", Environment: "prod"}
	run := func(fn func(pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, e.ten.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	run(func(tx pgx.Tx) error { return dso.IngestRelease(ctx, tx, actor, release) })
	verify := func(application bool) {
		run(func(tx pgx.Tx) error {
			c, err := dso.ApplicationContext(ctx, tx, actor, id)
			if err != nil {
				return err
			}
			if (c.LastRelease != nil) != application || (len(c.Services) > 0) != application || len(c.Repositories) != 1 {
				t.Errorf("unexpected context %+v", c)
			}
			var n int
			if err = tx.QueryRow(ctx, `select count(*) from releases where version='1.0'`).Scan(&n); err != nil {
				return err
			}
			if n != 1 {
				t.Errorf("history %d", n)
			}
			return nil
		})
	}
	verify(true)
	cfg := map[string]any{"repository": repo["id"], "role": "pipeline", "reason": "Separare eventi tecnici e versioni"}
	first := e.admin.do("PUT", url, cfg, 200)["items"].([]any)[0].(map[string]any)
	verify(false)
	release.Version = "2.0"
	reject := func(fn func(pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, e.ten.TenantID, db.TenantOpts{}, fn); err == nil {
			t.Fatal("unexpected application event")
		}
	}
	reject(func(tx pgx.Tx) error { return dso.IngestRelease(ctx, tx, actor, release) })
	reject(func(tx pgx.Tx) error {
		return dso.IngestDeployment(ctx, tx, actor, contract.Deployment{Service: svc, Version: "2.0", Status: "succeeded", Environment: "prod"})
	})
	cfg["role"] = "library"
	e.admin.do("PUT", url, cfg, 409)
	cfg["revision"] = first["revision"]
	next := e.admin.do("PUT", url, cfg, 200)["items"].([]any)[0].(map[string]any)
	reject(func(tx pgx.Tx) error { return dso.IngestRelease(ctx, tx, actor, release) })
	release.Environment = ""
	run(func(tx pgx.Tx) error { return dso.IngestRelease(ctx, tx, actor, release) })
	verify(false)
	cfg["revision"], cfg["role"] = next["revision"], "application"
	e.admin.do("PUT", url, cfg, 200)
	verify(true)
}

func TestRepositoryRoleKeepsDiscoveryConsent(t *testing.T) {
	e := newGHEnv(t)
	i, _ := e.setup()
	a := e.admin
	repo := e.repos(i)["esempio/ordini-api"]
	path := "/api/v1/devsecops/elements/" + repo["application"].(map[string]any)["id"].(string) + "/sources"
	modules := func(on bool) {
		a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": true, "discovery": on, "devsecops": true}}, 200)
	}
	modules(true)
	cfg := map[string]any{"repository": repo["id"], "role": "application", "enabled": true, "reason": "Verifica del contesto applicativo"}
	first := a.do("PUT", path, cfg, 200)["items"].([]any)[0].(map[string]any)
	cfg["role"], cfg["revision"] = "pipeline", first["revision"]
	modules(false)
	a.do("PUT", path, cfg, 403)
	delete(cfg, "enabled")
	a.do("PUT", path, cfg, 200)
	modules(true)
	out := a.do("GET", path, nil, 200)["items"].([]any)[0].(map[string]any)
	if out["role"] != "pipeline" || out["enabled"] != true {
		t.Fatal(out)
	}
}

func TestDiscoveryPipelineSource(t *testing.T) {
	e := newGHEnv(t)
	i, _ := e.setup()
	a := e.admin
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": true, "discovery": true, "devsecops": true}}, 200)
	provider := a.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Context test"}, 201)
	a.do("PUT", "/api/v1/ai/settings", map[string]any{"enabled": true, "deep": map[string]any{"provider_id": provider["id"], "model": "fake-deep"}}, 200)
	const name = "esempio/ordini-api"
	const file = ".github/workflows/scan.yml"
	repo := e.repos(i)[name]
	path := "/api/v1/devsecops/elements/" + repo["application"].(map[string]any)["id"].(string) + "/sources"
	e.fg.SetFile(name, "main", file, []byte("# ignored\non: push\njobs:\n  scan:\n    steps:\n      - uses: example/test@main\n      - run: omitted\n"))
	cfg := map[string]any{"repository": repo["id"], "role": "pipeline", "branch": "main", "enabled": true, "reason": "Verifica del contesto applicativo"}
	a.do("PUT", path, cfg, 200)
	key := a.do("POST", "/api/v1/discovery", map[string]any{"tenant": e.ten.TenantID, "action": "create", "title": "Orders", "text": "Analizzare ordini e correzioni"}, 200)["id"].(string)
	url := "/api/v1/discovery/" + key + "/assist"
	in := map[string]any{"tenant": e.ten.TenantID, "action": "explore", "rev": 1, "private": true, "kind": "auto", "mapping": map[string]any{"repo": name, "focus": "Pipeline workflow scan.yml"}}
	got := a.do("POST", url, in, 200)["evidence"].(map[string]any)
	target := got["targets"].([]any)[0].(map[string]any)
	if target["role"] != "pipeline" || target["application_version"] != false || target["versions"] != false {
		t.Fatal(target)
	}
	files, ok := got["files"].([]any)
	if !ok || len(files) != 1 {
		t.Fatal(got)
	}
	body := files[0].(map[string]any)["text"].(string)
	if files[0].(map[string]any)["line"] != float64(2) || !strings.Contains(body, "L6  uses: example/test@main") || strings.Contains(body, "omitted") {
		t.Fatal(body)
	}
}
