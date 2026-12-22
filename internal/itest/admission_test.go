//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/config"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

func admissionServer(t *testing.T, d *db.DB) (*user, string) {
	t.Helper()
	slug := fmt.Sprintf("admission-%d", time.Now().UnixNano())
	email := "admin@" + slug + ".test"
	ten, err := tenant.Create(t.Context(), d, tenant.CreateInput{Slug: slug, Name: "Admission", AdminEmail: email, AdminPassword: testPassword})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Web: os.DirFS(t.TempDir()), Dev: true, SessionTTL: time.Hour,
	}).Handler())
	t.Cleanup(srv.Close)
	u := login(t, srv.URL, email, testPassword)
	u.c.Timeout = 5 * time.Second
	return u, ten.TenantID
}

func expectUnavailable(resp *http.Response, err error) error {
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	var p api.Problem
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil {
		return err
	}
	if resp.StatusCode != 503 || resp.Header.Get("Content-Type") != "application/problem+json" || p.Status != 503 || p.Code != "internal.unavailable" || p.RequestID == "" {
		return fmt.Errorf("risposta inattesa %d %q %+v", resp.StatusCode, resp.Header.Get("Content-Type"), p)
	}
	return nil
}

// La connessione di osservazione usa il pool delle prove, indipendente dalle
// due connessioni applicative impegnate nella cancellazione della stessa riga.
func waitForSessionLocks(t *testing.T, observer *db.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	for {
		var n int
		// Il testo della query in attesa porta in testa il nome dato dal generatore: si cerca la cancellazione al suo interno.
		err := observer.App.QueryRow(ctx, `select count(*) from pg_stat_activity where datname = current_database()
			and wait_event_type='Lock' and query like '%delete from sessions where id = %'`).Scan(&n)
		if err != nil {
			t.Fatalf("attesa dei due blocchi: %v", err)
		}
		if n == 2 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestAdmissionUnderRowLock(t *testing.T) {
	observer := needDB(t)
	opts := config.DatabaseDefaults()
	opts.PoolSize, opts.AcquireTimeout, opts.LockTimeout = 2, 250*time.Millisecond, 2*time.Second
	// La seconda cancellazione può aspettare prima sulla tupla e poi sulla
	// transazione. Il limite complessivo impedisce che le due attese si sommino.
	opts.StatementTimeout = 2400 * time.Millisecond
	d, err := db.OpenConfigured(t.Context(), testPG.OwnerURL(), testPG.AppURL(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	u, tenantID := admissionServer(t, d)
	u.do("GET", "/readyz", nil, 200)
	tx, err := d.Owner.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	var id string
	if err := tx.QueryRow(t.Context(), "select id from sessions where active_tenant_id = $1 for update", tenantID).Scan(&id); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 2)
	start := time.Now()
	for range 2 {
		go func() { done <- expectUnavailable(u.c.Post(u.base+"/api/v1/auth/logout", "application/json", nil)) }()
	}
	waitForSessionLocks(t, observer)
	health := time.Now()
	u.do("GET", "/healthz", nil, 200)
	healthLatency := time.Since(health)
	if healthLatency >= opts.AcquireTimeout {
		t.Fatalf("vitalità in %v", healthLatency)
	}
	u.do("GET", "/readyz", nil, 503)
	// Senza cookie il login tenta una propria transazione prima di poter
	// verificare le credenziali. Il limite vale anche per questo percorso.
	anon := &http.Client{Timeout: time.Second}
	before := time.Now()
	if err := expectUnavailable(anon.Post(u.base+"/api/v1/auth/login", "application/json", strings.NewReader("{}"))); err != nil {
		t.Fatal(err)
	}
	acquireLatency := time.Since(before)
	if acquireLatency < opts.AcquireTimeout || acquireLatency >= time.Second {
		t.Fatalf("acquisizione in %v", acquireLatency)
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	lockLatency := time.Since(start)
	if lockLatency >= opts.StatementTimeout+time.Second {
		t.Fatalf("blocco di riga in %v", lockLatency)
	}
	if err := tx.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	u.do("GET", "/readyz", nil, 200)
	u.do("GET", "/api/v1/me", nil, 200)
	t.Logf("healthz 200 in %v, login 503 in %v, due logout 503 in %v, readyz 200 dopo il rilascio", healthLatency, acquireLatency, lockLatency)
}

// Con un'unica connessione il fornitore simulato può interrogare lo stesso pool
// solo se l'API ha già restituito la connessione usata per leggerne le impostazioni.
func TestAIProbeReleasesConnection(t *testing.T) {
	needDB(t)
	opts := config.DatabaseDefaults()
	opts.PoolSize, opts.AcquireTimeout = 1, 500*time.Millisecond
	d, err := db.OpenConfigured(t.Context(), testPG.OwnerURL(), testPG.AppURL(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	u, tenantID := admissionServer(t, d)
	var changeDuringProbe atomic.Bool
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/tags" {
			http.NotFound(w, r)
			return
		}
		if err := d.App.Ping(r.Context()); err != nil {
			t.Errorf("connessione trattenuta durante la chiamata: %v", err)
		}
		if changeDuringProbe.Swap(false) {
			_, err := d.Owner.Exec(r.Context(), `update ai_providers set updated_at=clock_timestamp(), name='Nuovo' where tenant_id=$1`, tenantID)
			if err != nil {
				t.Errorf("modifica concorrente: %v", err)
			}
		}
		_, _ = io.WriteString(w, `{"models":[{"name":"small:3b","capabilities":["completion"]}]}`)
	}))
	defer provider.Close()
	created := u.do("POST", "/api/v1/ai/providers", map[string]string{"kind": "ollama", "name": "Locale", "base_url": provider.URL}, 201)
	path := "/api/v1/ai/providers/" + created["id"].(string)
	u.do("GET", path+"/models", nil, 200)
	changeDuringProbe.Store(true)
	if got := u.do("POST", path+"/test", nil, 409); got["code"] != "ai.provider_changed" {
		t.Fatalf("conflitto inatteso %v", got)
	}
	if got := u.do("POST", path+"/test", nil, 200); fmt.Sprint(got["no_tools"]) != "[small:3b]" {
		t.Fatalf("modelli senza strumenti %v", got)
	}
}

func TestReadinessWithBusyOwnerPool(t *testing.T) {
	needDB(t)
	opts := config.DatabaseDefaults()
	opts.OwnerPoolSize, opts.AcquireTimeout = 1, 200*time.Millisecond
	d, err := db.OpenConfigured(t.Context(), testPG.OwnerURL(), testPG.AppURL(), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	u, _ := admissionServer(t, d)
	conn, err := d.Owner.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	if got := u.do("GET", "/readyz", nil, 503); got["code"] != "db.unavailable" {
		t.Fatalf("disponibilità inattesa %v", got)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, u.base+"/healthz", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer invalid")
	resp, err := u.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("vitalità con token %d", resp.StatusCode)
	}
	conn.Release()
	u.do("GET", "/readyz", nil, 200)
}
