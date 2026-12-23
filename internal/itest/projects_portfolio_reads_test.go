//go:build devtools

package itest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// readCounter conta le istruzioni che passano dal pool.
type readCounter struct{ n atomic.Int64 }

func (c *readCounter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	c.n.Add(1)
	return ctx
}

func (c *readCounter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

// Portafoglio ed elenco dei progetti leggono tutto in una volta: le letture al database non crescono con il numero di
// progetti, né per chi amministra né per chi passa dai controlli di visibilità.
func TestPortfolioReadsDoNotGrow(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	reads := &readCounter{}
	cfg := d.App.Config()
	cfg.ConnConfig.Tracer = reads
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	counted := *d
	counted.App = pool

	slug := strings.ReplaceAll("prr-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, projects.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Letture", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "editor@" + slug + ".test", Name: "editor",
		Password: testPassword, Roles: []string{"editor"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{DB: &counted, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap,
		Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	people := map[string]*user{}
	for _, who := range []string{"admin", "editor"} {
		people[who] = login(t, srv.URL, who+"@"+slug+".test", testPassword)
	}

	created := 0
	create := func(n int) {
		t.Helper()
		for range n {
			created++
			path := "/api/v1/projects/" + people["admin"].do("POST", "/api/v1/projects",
				map[string]any{"title": fmt.Sprintf("Progetto %d", created), "template": "mixed"}, http.StatusCreated)["key"].(string)
			for i, mode := range []string{"agile", "waterfall"} {
				people["admin"].do("POST", path+"/items", map[string]any{"kind": "work_package", "title": fmt.Sprintf("Parte %d", i), "delivery_mode": mode,
					"estimate_effort_days": 10, "start": "2027-01-04", "end": "2027-01-15"}, http.StatusCreated)
			}
			people["admin"].do("POST", path+"/items", map[string]any{"kind": "milestone", "title": "Go-live", "date": "2027-01-29"}, http.StatusCreated)
			people["admin"].do("POST", path+"/baselines", map[string]any{"note": "ok"}, http.StatusCreated)
		}
	}
	measure := func() map[string]int64 {
		t.Helper()
		out := map[string]int64{}
		for who, u := range people {
			for _, page := range []string{"/api/v1/projects/portfolio", "/api/v1/projects"} {
				before := reads.n.Load()
				got := u.do("GET", page, nil, http.StatusOK)
				list, _ := got["projects"].([]any)
				if list == nil {
					list, _ = got["items"].([]any)
				}
				if len(list) != created {
					t.Fatalf("%s %s: %d progetti, attesi %d", who, page, len(list), created)
				}
				out[who+" "+page] = reads.n.Load() - before
			}
		}
		return out
	}
	create(2)
	measure() // la prima lettura riempie ciò che il server tiene in memoria
	few := measure()
	create(5)
	for page, n := range measure() {
		if n != few[page] {
			t.Errorf("%s: %d letture con %d progetti, %d con 2", page, n, created, few[page])
		}
	}
}
