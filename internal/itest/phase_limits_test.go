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

// Tempi e persone delle valutazioni cambiano insieme al percorso: entrano in vigore con la versione, non quando si
// salva la bozza, e solo per mano di chi può cambiare quel tipo.
func TestReviewSettingsFollowTheVersion(t *testing.T) {
	e := newLinksEnv(t)
	admin := e.admin
	admin.do("PUT", "/api/v1/review-config/templates/q_short/draft", map[string]any{"definition": map[string]any{"name": "Breve",
		"sections": []any{map[string]any{"key": "g", "title": "Generale", "questions": []any{
			map[string]any{"key": "why", "label": "Perché?", "type": "text", "required": true}}}}}}, http.StatusOK)
	admin.do("POST", "/api/v1/review-config/templates/q_short/publish", map[string]any{}, http.StatusOK)
	unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Chi valuta", "kind": "department"}, http.StatusCreated)
	admin.do("POST", "/api/v1/review-config/types", map[string]any{"key": "short", "name": "Breve", "unit_id": unit["id"],
		"scope": "project", "template_key": "q_short"}, http.StatusCreated)
	typ := func() map[string]any {
		t.Helper()
		return admin.do("GET", "/api/v1/review-config", nil, http.StatusOK)["types"].([]any)[0].(map[string]any)
	}
	was := typ()
	key := was["key"].(string)
	set := []any{map[string]any{"key": key, "compile_days": 7, "sla_days": 9, "watch_days": 3, "watch_roles": []string{"project_manager"}}}
	def := admin.do("GET", "/api/v1/processes/project_standard", nil, http.StatusOK)["current"].(map[string]any)
	def["phases"].([]any)[0].(map[string]any)["max_days"] = 12
	admin.do("PUT", "/api/v1/processes/project_standard/draft",
		map[string]any{"definition": def, "notes": "", "changes": map[string]any{"reviews": set}}, http.StatusOK)
	if now := typ(); now["sla_days"] != was["sla_days"] {
		t.Fatalf("la bozza non cambia niente: %v", now["sla_days"])
	}
	admin.do("POST", "/api/v1/processes/project_standard/publish", map[string]any{"notes": ""}, http.StatusOK)
	if now := typ(); now["compile_days"] != float64(7) || now["sla_days"] != float64(9) || now["watch_days"] != float64(3) {
		t.Fatalf("tempi dopo la pubblicazione: %v %v %v", now["compile_days"], now["sla_days"], now["watch_days"])
	}

	// Anche senza toccare il percorso; valori sbagliati e tipi inesistenti si rifiutano.
	change := func(r map[string]any, want int) {
		t.Helper()
		admin.do("POST", "/api/v1/processes/project_standard/changes", map[string]any{"reviews": []any{r}}, want)
	}
	change(map[string]any{"key": key, "sla_days": 4}, http.StatusNoContent)
	if now := typ(); now["sla_days"] != float64(4) || now["compile_days"] != float64(7) {
		t.Fatalf("cambia solo ciò che si chiede: %v %v", now["sla_days"], now["compile_days"])
	}
	change(map[string]any{"key": key, "sla_days": 0}, http.StatusUnprocessableEntity)
	change(map[string]any{"key": "inventata", "sla_days": 4}, http.StatusNotFound)
	e.users["pm"].do("POST", "/api/v1/processes/project_standard/changes", map[string]any{"reviews": set}, http.StatusForbidden)
}
