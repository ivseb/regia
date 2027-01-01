//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/db"
)

// Un progetto che resta in una fase oltre il limite fa avvisare una volta i ruoli scelti; tornandoci il conto riparte.
func TestPhaseLimit(t *testing.T) {
	e := newLinksEnv(t)
	d, ctx := needDB(t), context.Background()
	def := e.definition("project_standard")
	first := def["initial"].(string)
	limit := func(roles ...any) map[string]any {
		for _, p := range def["phases"].([]any) {
			if m := p.(map[string]any); m["name"] == first {
				m["max_days"], m["late_roles"] = 5, roles
			}
		}
		return e.admin.do("PUT", "/api/v1/processes/project_standard/draft", map[string]any{"definition": def}, http.StatusOK)
	}
	if out := jsonString(limit("ruolo_inventato")["draft_problems"]); !strings.Contains(out, "ruolo_inventato") {
		t.Fatalf("un ruolo che non esiste va detto: %s", out)
	}
	limit("project_manager")
	e.admin.do("POST", "/api/v1/processes/project_standard/publish", map[string]any{"notes": "limite"}, http.StatusOK)

	pm := e.users["pm"]
	pj := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Fermo", "template": "waterfall", "manager_id": pm.member}, http.StatusCreated)
	id, key := pj["id"].(string), pj["key"].(string)
	eng := engine.New()
	check := func(at time.Time) int {
		t.Helper()
		var n int
		if err := d.InTenant(ctx, e.ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			var err error
			n, err = eng.CheckPhaseLimitsTenant(ctx, tx, at)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	now := time.Now()
	if n := check(now.AddDate(0, 0, 4)); n != 0 {
		t.Fatalf("avviso prima del limite: %d", n)
	}
	if n := check(now.AddDate(0, 0, 21)); n != 1 || slaEvents(pm, key)["phase_limit"] != 1 {
		t.Fatalf("avviso oltre il limite: %d %v", n, slaEvents(pm, key))
	}
	if n := check(now.AddDate(0, 0, 30)); n != 0 {
		t.Fatalf("avviso ripetuto: %d", n)
	}
	// Esce e torna: è un'altra permanenza.
	for _, to := range []string{"Sospeso", first} {
		e.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to, "comment": "In attesa del fornitore"}, http.StatusOK)
	}
	if n := check(time.Now().AddDate(0, 0, 21)); n != 1 {
		t.Fatalf("la seconda permanenza ha il suo avviso: %d", n)
	}
}
