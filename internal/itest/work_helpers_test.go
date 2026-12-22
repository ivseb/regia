//go:build devtools

// Aiuti per le prove del lavoro svolto e delle ore.

package itest

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

func newOndata3bEnv(t *testing.T, people map[string]tenant.MemberInput) *ondata3bEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("o3b-"+time.Now().Format("150405.000000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ondata 3B", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range people {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", strings.ToUpper(name[:1])+name[1:], testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	dso := devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	e := &ondata3bEnv{t: t, ten: ten, users: map[string]*user{"admin": login(t, srv.URL, "admin@"+slug+".test", testPassword)}}
	for name := range people {
		e.users[name] = login(t, srv.URL, name+"@"+slug+".test", testPassword)
	}
	return e
}

type ondata3bEnv struct {
	t     *testing.T
	ten   tenant.Created
	users map[string]*user
}

// auditPayloads: i payload delle voci del registro con l'azione indicata, dalla più recente.
func (e *ondata3bEnv) auditPayloads(action string) []map[string]any {
	e.t.Helper()
	rows, err := needDB(e.t).Owner.Query(context.Background(), `select payload from audit_log where tenant_id = $1 and action = $2 order by seq desc`, e.ten.TenantID, action)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var p map[string]any
		if err := rows.Scan(&p); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}
