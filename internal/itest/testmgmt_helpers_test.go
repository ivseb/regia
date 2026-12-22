//go:build devtools

// Aiuti per le prove della gestione dei test.

package itest

import (
	"context"
	"log/slog"
	"net/http"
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
	almconn "regia/internal/modules/devsecops/connectors/alm"
	"regia/internal/modules/grc"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

func newTMEnv(t *testing.T, prefix string) *tmEnv { return newTMEnvWith(t, prefix, nil) }

// tmEnv è l'ambiente dei test della gestione dei test: un tenant con lavoro e architettura,
// un team «Web» con il suo spazio, il modulo acceso, un responsabile dei test, un tester e un
// lettore.
type tmEnv struct {
	srv                       *httptest.Server
	url                       string
	slug                      string
	admin, qa, tester, viewer *user
}

// newTMEnvWith come newTMEnv, con il connettore ALM (per la migrazione).
func newTMEnvWith(t *testing.T, prefix string, almSvc *almconn.Service) *tmEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	eng := engine.New()
	ap := approval.Register(eng)
	rq := requirements.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Requirements: rq, Devsecops: devsecops.Register(eng, rq), GRC: grc.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(), ALM: almSvc,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Test", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, work.Provision, grc.Provision}}); err != nil {
		t.Fatal(err)
	}
	e := &tmEnv{srv: srv, url: srv.URL, slug: slug, admin: login(t, srv.URL, "admin@"+slug+".test", testPassword)}
	e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	e.admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]any{"testing": true}}, http.StatusOK)
	// I ruoli di sistema nascono con la preparazione del modulo: i membri li ricevono dopo.
	for name, roles := range map[string][]string{"qa": {"test_manager"}, "tester": {"tester"}, "viewer": {"viewer"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	e.qa = login(t, srv.URL, "qa@"+slug+".test", testPassword)
	e.tester = login(t, srv.URL, "tester@"+slug+".test", testPassword)
	e.viewer = login(t, srv.URL, "viewer@"+slug+".test", testPassword)
	return e
}
