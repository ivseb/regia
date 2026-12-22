//go:build devtools

// Aiuti per le prove di database, avvio, prontezza e lingua.

package itest

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/access"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/grc"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/embeddedpg"
	"regia/internal/platform/tenant"
)

// newLangEnv crea un tenant con tutti i moduli nella lingua indicata e un server di prova.
func newLangEnv(t *testing.T, lang string) (slug, tenantID string, admin *user, all []tenant.Provisioner) {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	all = []tenant.Provisioner{demand.Provision, architecture.Provision, portfolio.Provision, finance.Provision,
		reviews.Provision, work.Provision, requirements.Provision, risk.Provision, grc.Provision, knowledge.Provision}
	slug = strings.ReplaceAll("lingua-"+lang+"-"+time.Now().Format("150405.000000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Lingua " + lang, Language: lang,
		AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: all})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	return slug, ten.TenantID, login(t, srv.URL, "admin@"+slug+".test", testPassword), all
}

// headerTransport aggiunge un'intestazione a ogni richiesta (per provare Accept-Language).
type headerTransport struct{ k, v string }

func (h headerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set(h.k, h.v)
	return http.DefaultTransport.RoundTrip(r)
}

func wantLang(t *testing.T, label string, me map[string]any, effective, source string) {
	t.Helper()
	e, s := langOf(t, me)
	if e != effective || s != source {
		t.Fatalf("%s: lingua %s da %s, attesa %s da %s", label, e, s, effective, source)
	}
}

var quietLog = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))

// scratchDB crea un database vuoto sullo stesso server dei test e ne restituisce l'URL.
func scratchDB(t *testing.T, prefix string) string {
	t.Helper()
	ctx := context.Background()
	name := fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	if _, err := needDB(t).Owner.Exec(ctx, "create database "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = testDB.Owner.Exec(context.Background(), "drop database if exists "+name+" with (force)")
	})
	return strings.Replace(testPG.OwnerURL(), "dbname="+embeddedpg.Database, "dbname="+name, 1)
}

func scratchPool(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	p, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// Il processo figlio ha pool, sessioni HTTP e cache propri. Dalla pipe riceve
// il tenant su cui eseguire il lavoro mentre l'altro processo tiene i blocchi.
func runReplica() error {
	ctx := context.Background()
	d, err := db.Open(ctx, os.Getenv("REGIA_TEST_OWNER"), os.Getenv("REGIA_TEST_APP"))
	if err != nil {
		return err
	}
	defer d.Close()
	srv, risks, closeServer := replicaAPI(d, os.Getenv("REGIA_TEST_REPLICA"))
	defer closeServer()
	fmt.Println(srv.URL)
	for input := bufio.NewScanner(os.Stdin); input.Scan(); {
		err := d.InTenant(ctx, input.Text(), db.TenantOpts{}, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, "set local lock_timeout = '500ms'"); err != nil {
				return err
			}
			rep, err := risks.CheckDeadlinesTenant(ctx, tx)
			if err != nil {
				return err
			}
			if rep.Reviews != 0 {
				return fmt.Errorf("avvisi duplicati: %d", rep.Reviews)
			}
			n, err := access.New(d, nil, "").RunTenant(ctx, tx)
			if err != nil {
				return err
			}
			if n != 0 {
				return fmt.Errorf("promemoria duplicati: %d", n)
			}
			return nil
		})
		if err != nil {
			return err
		}
		fmt.Println("ok")
	}
	return nil
}

func langOf(t *testing.T, me map[string]any) (effective, source string) {
	t.Helper()
	l, ok := me["language"].(map[string]any)
	if !ok {
		t.Fatalf("/me senza lingua: %v", me)
	}
	return l["effective"].(string), l["source"].(string)
}

func replicaAPI(d *db.DB, dir string) (*httptest.Server, *risk.Service, func()) {
	eng := engine.New()
	ap := approval.Register(eng)
	risks := risk.Register(eng, ap)
	s := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Risk: risks,
		Demand: demand.Register(eng, ap), Arch: architecture.Register(eng), Work: work.Register(eng),
		Log: quietLog, Web: os.DirFS(dir), FilesDir: dir, Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(s.Handler())
	return srv, risks, func() { s.Close(); srv.Close() }
}
