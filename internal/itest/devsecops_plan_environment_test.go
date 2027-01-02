//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// L'ambiente di un piano indicato con un alias diventa quello dell'organizzazione, altrimenti il piano non si
// aggancerebbe mai al rilascio. Un nome ancora mai visto resta com'è scritto.
func TestPlanEnvironmentFollowsTheOrganizationNames(t *testing.T) {
	e := newAvantiEnv(t, "plenv")
	if _, err := e.d.Owner.Exec(context.Background(), `insert into environments (tenant_id, name, is_production, ordinal, kind, aliases)
		values ($1, 'collaudo', false, 10, 'testing', array['uat'])`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	plan := func(version, env string, want int) map[string]any {
		return e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": version, "application": "SIN", "environment": env}, want)
	}
	for version, env := range map[string]string{"1.0.1": "Collaudo", "1.0.2": "uat"} {
		if p := chgObj(plan(version, env, http.StatusCreated)["plan"]); p["environment"] != "collaudo" {
			t.Fatalf("ambiente del piano da %q: %v", env, p["environment"])
		}
	}
	// Un ambiente nasce con il primo deploy: il primo rilascio si pianifica prima che ci sia.
	if p := chgObj(plan("1.0.3", "Preproduzione", http.StatusCreated)["plan"]); p["environment"] != "preproduzione" {
		t.Fatalf("ambiente non ancora usato: %v", p["environment"])
	}
}
