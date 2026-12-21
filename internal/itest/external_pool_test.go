//go:build devtools

package itest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"regia/internal/platform/config"
	"regia/internal/platform/db"
	"regia/internal/platform/doctor"
)

func TestDatabasePoolLimits(t *testing.T) {
	needDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	opts := config.Database{PoolSize: 1, OwnerPoolSize: 1, AcquireTimeout: 200 * time.Millisecond, ConnectTimeout: 2 * time.Second, LockTimeout: 350 * time.Millisecond, StatementTimeout: 4 * time.Second, IdleTransactionTimeout: 10 * time.Second}
	d, err := db.OpenConfigured(ctx, testPG.OwnerURL(), testPG.AppURL(), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for name, pool := range map[string]*pgxpool.Pool{"app": d.App, "owner": d.Owner} {
		t.Run(name, func(t *testing.T) {
			if cfg := pool.Config(); cfg.MaxConns != 1 || cfg.ConnConfig.ConnectTimeout != opts.ConnectTimeout {
				t.Fatal("dimensione o tempo di connessione errato")
			}
			conn, err := pool.Acquire(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Release()
			var ok bool
			if err := conn.QueryRow(ctx, `select current_setting('lock_timeout')::interval=interval '350 milliseconds'
   and current_setting('statement_timeout')::interval=interval '4 seconds'
   and current_setting('idle_in_transaction_session_timeout')::interval=interval '10 seconds'`).Scan(&ok); err != nil || !ok {
				t.Fatalf("limiti di sessione: %v, %v", ok, err)
			}
			early, stop := context.WithTimeout(db.WithAcquireTracking(ctx), 10*time.Millisecond)
			defer stop()
			if err := pool.Ping(early); !errors.Is(err, context.DeadlineExceeded) || db.AcquireTimedOut(early) {
				t.Fatalf("scadenza del chiamante: %v", err)
			}
			request := db.WithAcquireTracking(ctx)
			if _, err := pool.Exec(request, "select 1"); !errors.Is(err, context.DeadlineExceeded) || !db.AcquireTimedOut(request) || request.Err() != nil {
				t.Fatalf("attesa nel pool: %v", err)
			}
			conn.Release()
			// Un'istruzione già avviata può durare più dell'attesa per una connessione.
			next := db.WithAcquireTracking(ctx)
			if _, err := pool.Exec(next, "select pg_sleep(0.25)"); err != nil || db.AcquireTimedOut(next) {
				t.Fatalf("riuso: %v", err)
			}
		})
	}
}

func TestExternalDatabaseChecks(t *testing.T) {
	d := needDB(t)
	r := &doctor.Report{}
	doctor.External(t.Context(), r, d)
	if r.Failed() {
		t.Fatalf("controllo inatteso: %+v", r.Checks)
	}
	swapped := &db.DB{App: d.Owner, Owner: d.App}
	r = &doctor.Report{}
	doctor.External(t.Context(), r, swapped)
	failed := map[string]bool{}
	for _, c := range r.Checks {
		if c.Level == doctor.Fail {
			failed[c.Area] = true
		}
	}
	if !failed["piattaforma"] || !failed["applicazione"] {
		t.Fatalf("ruoli invertiti accettati: %+v", r.Checks)
	}
}
