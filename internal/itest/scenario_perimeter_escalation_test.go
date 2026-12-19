//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// S36: il responsabile di un'unità non può darsi Finanza sull'organizzazione, né darsi un ruolo su un
// altro reparto, né darsi un ruolo (anche delegabile) sul proprio reparto; nulla di tutto questo crea incarichi.
func TestScenarioUnitManagerCannotEscalate(t *testing.T) {
	e := newTracEnv(t)
	head := unitMember(t, e, "capo")
	claims := spUnit(t, e, "Reparto sinistri", "department", "", head.member)
	payments := spUnit(t, e, "Reparto pagamenti", "department", "", "")
	finance, editor := spRole(t, e, "finance"), spRole(t, e, "editor")

	// Finanza sull'organizzazione: la strada dell'amministrazione è chiusa a chi non amministra.
	head.do("POST", "/api/v1/admin/roles/"+finance+"/assignments", map[string]any{"member_id": head.member}, http.StatusForbidden)
	// Finanza sul proprio reparto: ruolo non delegabile.
	head.do("POST", "/api/v1/org/units/"+claims+"/assignments", map[string]any{"role_id": finance, "member_id": head.member, "reason": "Mi servono i conti"}, http.StatusForbidden)
	// Un ruolo delegabile su un altro reparto, a sé stesso e a un collega.
	head.do("POST", "/api/v1/org/units/"+payments+"/assignments", map[string]any{"role_id": editor, "member_id": head.member, "reason": "Aiuto i pagamenti"}, http.StatusForbidden)
	other := unitMember(t, e, "collega")
	head.do("POST", "/api/v1/org/units/"+payments+"/assignments", map[string]any{"role_id": editor, "member_id": other.member, "reason": "Aiuto i pagamenti"}, http.StatusForbidden)
	// Un ruolo delegabile a sé stesso sul proprio reparto.
	head.do("POST", "/api/v1/org/units/"+claims+"/assignments", map[string]any{"role_id": editor, "member_id": head.member, "reason": "Mi aiuto da solo"}, http.StatusUnprocessableEntity)

	var granted int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from role_assignments where tenant_id = $1 and member_id = $2 and revoked_at is null`, e.tenantID, head.member).Scan(&granted); err != nil {
		t.Fatal(err)
	}
	if granted != 0 {
		t.Fatalf("il responsabile ha ottenuto %d incarichi che non poteva darsi", granted)
	}
}
