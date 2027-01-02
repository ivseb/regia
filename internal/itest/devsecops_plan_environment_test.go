//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Un rilascio si pianifica solo su un ambiente dell'organizzazione: un nome che nessuna pipeline manda non si
// aggancerebbe mai al rilascio. L'alias diventa il nome dell'ambiente; i nomi di produzione della configurazione
// valgono anche prima del primo deploy.
func TestPlanEnvironmentMustExist(t *testing.T) {
	e := newAvantiEnv(t, "plenv")
	if _, err := e.d.Owner.Exec(context.Background(), `insert into environments (tenant_id, name, is_production, ordinal, kind, aliases)
		values ($1, 'collaudo', false, 10, 'testing', array['uat'])`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	plan := func(version, env string, want int) map[string]any {
		return e.rm.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": version, "application": "SIN", "environment": env}, want)
	}
	if r := plan("1.0.0", "Ambiente inventato", http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.environment_unknown" {
		t.Fatalf("ambiente che l'organizzazione non ha: %v", r)
	}
	for version, env := range map[string]string{"1.0.1": "Collaudo", "1.0.2": "uat"} {
		if p := chgObj(plan(version, env, http.StatusCreated)["plan"]); p["environment"] != "collaudo" {
			t.Fatalf("ambiente del piano da %q: %v", env, p["environment"])
		}
	}
	plan("1.0.3", "production", http.StatusCreated)
}
