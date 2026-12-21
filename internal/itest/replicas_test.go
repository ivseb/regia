//go:build devtools

package itest

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/access"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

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

func startReplica(t *testing.T) (string, func(string) error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), "REGIA_TEST_REPLICA="+t.TempDir(), "REGIA_TEST_OWNER="+testPG.OwnerURL(), "REGIA_TEST_APP="+testPG.AppURL())
	cmd.Stderr = os.Stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		if err := cmd.Wait(); err != nil {
			t.Errorf("secondo processo: %v", err)
		}
	})
	out := bufio.NewScanner(stdout)
	if !out.Scan() || !strings.HasPrefix(out.Text(), "http://127.0.0.1:") {
		t.Fatal("secondo processo non avviato")
	}
	return out.Text(), func(id string) error {
		if _, err := fmt.Fprintln(stdin, id); err != nil {
			return err
		}
		if !out.Scan() || out.Text() != "ok" {
			return fmt.Errorf("secondo giro delle scadenze non riuscito")
		}
		return nil
	}
}

func TestTwoProcesses(t *testing.T) {
	d := needDB(t)
	ctx := t.Context()
	slug := fmt.Sprintf("replicas-%d", time.Now().UnixNano())
	email := "admin@" + slug + ".test"
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Repliche", AdminEmail: email, AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	srv, risks, closeServer := replicaAPI(d, t.TempDir())
	defer closeServer()
	other, check := startReplica(t)
	one := login(t, srv.URL, email, testPassword)
	two := &user{t: t, base: other, c: one.c, member: one.member}
	two.do("GET", "/api/v1/me", nil, http.StatusOK)
	checkReplicaViews(t, one, two)
	owner, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "owner@" + slug + ".test", Name: "Titolare", Password: testPassword, Roles: []string{"editor"}})
	if err != nil {
		t.Fatal(err)
	}
	one.do("POST", "/api/v1/risks", map[string]any{"title": "Verifica", "owner_id": owner, "review_due": "2020-01-01"}, http.StatusCreated)
	one.do("PUT", "/api/v1/admin/members/"+owner+"/expiry", map[string]any{"access_until": time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)}, http.StatusNoContent)
	err = d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		rep, err := risks.CheckDeadlinesTenant(ctx, tx)
		if err != nil {
			return err
		}
		if rep.Reviews != 1 {
			return fmt.Errorf("primo giro: %d avvisi, atteso uno", rep.Reviews)
		}
		n, err := access.New(d, nil, "").RunTenant(ctx, tx)
		if err != nil {
			return err
		}
		if n != 1 {
			return fmt.Errorf("primo giro: %d promemoria, atteso uno", n)
		}
		return check(ten.TenantID)
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := check(ten.TenantID); err != nil {
		t.Fatal(err)
	}
	for _, event := range []string{"risk_review_due", "expiry_soon"} {
		var count int
		err = d.Owner.QueryRow(ctx, `select count(*) from notifications where tenant_id=$1 and member_id=$2 and payload->>'event'=$3`, ten.TenantID, owner, event).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("avvisi %s: %d, %v", event, count, err)
		}
	}
	// Ripresentare esattamente il cookie revocato, anche se il browser lo ha cancellato.
	origin, _ := url.Parse(srv.URL)
	cookies := one.c.Jar.Cookies(origin)
	if len(cookies) == 0 {
		t.Fatal("cookie assente")
	}
	two.do("POST", "/api/v1/auth/logout", nil, http.StatusNoContent)
	for _, u := range []*user{one, two} {
		u.c.Jar.SetCookies(origin, cookies)
		u.do("GET", "/api/v1/me", nil, http.StatusUnauthorized)
	}
	t.Log("Due processi, un solo avviso per rischio e scadenza di accesso, sessione revocata rifiutata da entrambi")
}

func checkReplicaViews(t *testing.T, one, two *user) {
	t.Helper()
	cached := func(u *user) bool {
		res, err := u.c.Get(u.base + "/api/v1/dashboard/portfolio")
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		_, _ = io.Copy(io.Discard, res.Body)
		if res.StatusCode != http.StatusOK {
			t.Fatalf("cruscotto: HTTP %d", res.StatusCode)
		}
		return res.Header.Get("X-Cache") == "hit"
	}
	for _, u := range []*user{one, two} {
		if cached(u) || !cached(u) {
			t.Fatal("cache del processo non indipendente")
		}
	}
	silent(t, two, "scrittura nell'altro processo", func() {
		announced(t, one, "nuovo team", func() {
			one.do("POST", "/api/v1/teams", map[string]any{"name": "Verifica"}, http.StatusCreated)
		})
	})
	if cached(one) || !cached(two) {
		t.Fatal("l'invalidazione della cache non è più locale")
	}
	t.Log("Eventi SSE e invalidazione della cache limitati al processo di scrittura")
}
