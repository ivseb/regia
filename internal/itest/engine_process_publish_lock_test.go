//go:build devtools

package itest

import (
	"net/http"
	"testing"
	"time"
)

// Pubblicare un processo mentre un'altra operazione, che ha già scritto nel registro, tocca le fasi dello stesso tipo: una aspetta
// l'altra e riescono tutte e due.
func TestPublishWaitsForTheAuditBeforeTouchingPhases(t *testing.T) {
	e := newBudgetEnv(t, "pubblica")
	key := "processo_insieme"
	e.admin.do("POST", "/api/v1/processes", map[string]any{"key": key, "name": "Processo insieme", "type": "business_request", "copy_from": "demand_standard"}, http.StatusCreated)
	tx, err := testDB.Owner.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(t.Context()) }()
	if _, err := tx.Exec(t.Context(), `select pg_advisory_xact_lock(hashtextextended('mytrack.audit:' || $1::text, 0))`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	done := make(chan rawResp, 1)
	go func() {
		done <- e.admin.doRaw("POST", "/api/v1/processes/"+key+"/publish", map[string]any{"notes": "Prima versione"})
	}()
	waiting := false
	for range 100 {
		if err := testDB.Owner.QueryRow(t.Context(), `select exists (select 1 from pg_locks where locktype = 'advisory' and not granted and pid <> pg_backend_pid())`).Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !waiting {
		t.Fatal("la pubblicazione deve aspettare il registro")
	}
	if _, err := tx.Exec(t.Context(), `update options o set ordinal = o.ordinal from element_types ty
		where ty.tenant_id = $1 and ty.key = 'business_request' and o.tenant_id = ty.tenant_id and o.option_set_id = ty.state_set_id`, e.tenantID); err != nil {
		t.Fatalf("le fasi sono libere finché la pubblicazione aspetta: %v", err)
	}
	if err := tx.Commit(t.Context()); err != nil {
		t.Fatal(err)
	}
	if r := <-done; r.status != http.StatusOK {
		t.Fatalf("poi la pubblicazione riesce: %d %s", r.status, r.body)
	}
}
