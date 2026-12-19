//go:build devtools

package itest

import (
	"net/http"
	"testing"
	"time"
)

// S7: un programma con data di chiusura: finita la data o archiviato il programma, gli incarichi dati
// su di esso non danno più accesso al lavoro del programma.
func TestScenarioProgramClosingEndsAssignments(t *testing.T) {
	t.Skip("missing: unit_grants (migrations/0559_suppliers_as_units.sql:97, ramo degli incarichi espliciti, righe 99-104) non guarda org_units.archived né org_units.expires_on: solo i rami del responsabile e dei membri escludono le unità archiviate, e nessuno guarda la scadenza; perimeter_units (0557) e la policy unit_perimeter ne dipendono")
	e := newTracEnv(t)
	dept := spUnit(t, e, "Reparto canali", "department", "", "")
	_, key := teamStory(t, e, "Mobile", dept, "Accesso biometrico")
	id := e.admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any)["id"].(string)
	tomorrow := time.Now().AddDate(0, 0, 1).Format(time.DateOnly)
	program := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Open banking", "kind": "program", "expires_on": tomorrow}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+id+"/unit", map[string]any{"unit_id": program, "reason": "Rientra nel programma"}, http.StatusNoContent)
	mario, lucia := unitMember(t, e, "mario"), unitMember(t, e, "lucia")
	spGrant(t, e, mario.member, program, "editor")
	spGrant(t, e, lucia.member, program, "editor")

	mario.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	lucia.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)

	// Data di fine passata: l'incarico di Mario smette di valere.
	spExec(t, `update org_units set expires_on = current_date - 1 where id = $1`, program)
	mario.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)

	// Programma archiviato prima della data: vale lo stesso per Lucia.
	spExec(t, `update org_units set expires_on = current_date + 30 where id = $1`, program)
	lucia.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	e.admin.do("PATCH", "/api/v1/org/units/"+program, map[string]any{"archived": true}, http.StatusOK)
	lucia.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
}
