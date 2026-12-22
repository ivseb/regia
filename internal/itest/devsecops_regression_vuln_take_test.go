//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// La presa in carico vuole la scrittura sull'applicazione del rilievo: chi scrive su un'altra applicazione
// non la prende in carico, chi scrive su quella sì; chi fa sicurezza passa ovunque.
func TestRegressionDevSecOpsVulnTakeNeedsWriteOnApplication(t *testing.T) {
	e := newDsoVulnRegressionEnv(t)
	const V = dsoVulnRegressionV
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := e.d.Owner.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Le due applicazioni stanno in due spazi riservati: la vetrina in uno spazio a parte.
	var ordSpace string
	if err := e.d.Owner.QueryRow(ctx, `select space_id::text from elements where tenant_id = $1 and ref = $2`, e.a.tenantID, e.apps["ORD"]).Scan(&ordSpace); err != nil {
		t.Fatal(err)
	}
	var webSpace string
	if err := e.d.Owner.QueryRow(ctx, `select id::text from spaces where tenant_id = $1 and id <> $2::uuid order by key limit 1`, e.a.tenantID, ordSpace).Scan(&webSpace); err != nil {
		t.Fatal(err)
	}
	exec(`update elements set space_id = $3::uuid where tenant_id = $1 and ref = $2`, e.a.tenantID, e.apps["WEB"], webSpace)
	exec(`update spaces set settings = settings || '{"access":"restricted"}' where tenant_id = $1 and id in ($2::uuid, $3::uuid)`, e.a.tenantID, ordSpace, webSpace)
	// dm ha il ruolo di scrittura solo sullo spazio degli ordini.
	exec(`insert into role_assignments (tenant_id, space_id, role_id, member_id)
		select tenant_id, $2::uuid, id, $3::uuid from roles where tenant_id = $1 and key = 'editor'`, e.a.tenantID, ordSpace, e.u("dm").member)

	take := func(who, cve string) map[string]any {
		return e.u(who).do("POST", V+"/bulk", map[string]any{"ids": []string{e.ids["CVE-2026-"+cve]}, "action": "take"}, http.StatusOK)
	}
	if r := take("dm", "90011"); r["changed"] != 0.0 || r["skipped"] != 1.0 || e.stage("CVE-2026-90011") != "open" {
		t.Fatalf("scrittura su un'altra applicazione: %v, stadio %s", r, e.stage("CVE-2026-90011"))
	}
	if r := take("dm", "90005"); r["changed"] != 1.0 || e.stage("CVE-2026-90005") != "taken" {
		t.Fatalf("scrittura sull'applicazione: %v, stadio %s", r, e.stage("CVE-2026-90005"))
	}
	if r := take("sec", "90011"); r["changed"] != 1.0 || e.stage("CVE-2026-90011") != "taken" {
		t.Fatalf("chi fa sicurezza passa ovunque: %v", r)
	}
}
