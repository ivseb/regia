//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// L'anteprima di un incarico dice cosa cambia: quanti oggetti stanno nell'ambito, quanti la persona potrà leggere
// o modificare e oggi no, e quante persone riguarda un incarico dato a un'unità.
func TestAssignmentPreviewImpact(t *testing.T) {
	e := newTracEnv(t)
	dept := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto Pagamenti", "kind": "department"}, http.StatusCreated)["id"].(string)
	teamSpace, _ := teamStory(t, e, "Team Incassi", dept, "Riconciliazione")
	teamStory(t, e, "Team Rimborsi", dept, "Storno")
	team := teamOf(t, e, teamSpace)
	reader := e.admin.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Lettura pagamenti", "description": "",
		"permissions": []string{"element.read"}}, http.StatusCreated)["id"].(string)
	lucia := unitMember(t, e, "lucia")
	e.admin.do("PUT", "/api/v1/org/units/"+team+"/members/"+lucia.member, map[string]any{"role": "member"}, http.StatusOK)

	impact := func(unit string, in map[string]any) map[string]any {
		t.Helper()
		in["role_id"], in["reason"] = reader, "Segue i pagamenti"
		return asObj(e.admin.do("POST", "/api/v1/org/units/"+unit+"/assignments/preview", in, http.StatusOK)["impact"])
	}
	global := impact(dept, map[string]any{"member_id": e.admin.member})
	if global["new_read"].(float64) != 0 {
		t.Fatalf("un amministratore legge già tutto: %v", global)
	}
	first := impact(dept, map[string]any{"member_id": lucia.member})
	total := first["elements"].(float64)
	if total < 2 || first["new_write"].(float64) != 0 || first["people"].(float64) != 1 {
		t.Fatalf("anteprima sul reparto: %v", first)
	}
	// Lucia legge già il suo team: in più vede solo gli oggetti dell'altro.
	if nr := first["new_read"].(float64); nr <= 0 || nr >= total {
		t.Fatalf("oggetti nuovi da leggere: %v su %v", nr, total)
	}
	if only := impact(dept, map[string]any{"member_id": lucia.member, "only_this_unit": true}); only["elements"].(float64) != 0 {
		t.Fatalf("solo il reparto, senza i team: %v", only)
	}
	if byUnit := impact(dept, map[string]any{"holder_unit_id": team}); byUnit["people"].(float64) != 1 || byUnit["new_read"] != first["new_read"] {
		t.Fatalf("incarico dato al team: %v", byUnit)
	}
	e.admin.do("POST", "/api/v1/org/units/"+dept+"/assignments", map[string]any{"role_id": reader, "member_id": lucia.member, "reason": "Segue i pagamenti"}, http.StatusCreated)
	if again := impact(dept, map[string]any{"member_id": lucia.member}); again["new_read"].(float64) != 0 {
		t.Fatalf("dopo l'incarico non cambia più nulla: %v", again)
	}
}
