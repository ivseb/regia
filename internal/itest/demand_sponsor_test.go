//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// TestSponsorComesFromTheOrgChart: lo sponsor proposto è il primo responsabile sopra chi chiede, mai chi apre la richiesta
// se l'organizzazione non lo permette, mai una persona che non ha più accesso.
func TestSponsorComesFromTheOrgChart(t *testing.T) {
	e := newTracEnv(t)
	// Chi c'era prima della società non ne fa parte, e non può aprire richieste.
	outsider := unitMember(t, e, "estranea")
	company := companyOf(t, e)
	top, director, head, clerk := unitMember(t, e, "presidente"), unitMember(t, e, "direttrice"), unitMember(t, e, "capo"), unitMember(t, e, "impiegata")
	if _, err := testDB.Owner.Exec(t.Context(), `update org_units set manager_id = $2 where id = $1`, company, top.member); err != nil {
		t.Fatal(err)
	}
	division := spUnit(t, e, "Direzione clienti", "division", company, director.member)
	office := spUnit(t, e, "Area digitale", "department", division, head.member)
	empty := spUnit(t, e, "Reparto senza capo", "department", "", "")
	outsider.do("GET", "/api/v1/demand/sponsor?unit="+office, nil, http.StatusForbidden)
	for _, unit := range []string{office, empty} {
		e.admin.do("PUT", "/api/v1/org/units/"+unit+"/members/"+clerk.member, map[string]any{"role": "member"}, http.StatusOK)
	}
	proposed := func(u *user, unit string) (member, from string) {
		t.Helper()
		p, ok := u.do("GET", "/api/v1/demand/sponsor?unit="+unit, nil, http.StatusOK)["proposal"].(map[string]any)
		if !ok {
			return "", ""
		}
		return p["member_id"].(string), p["unit"].(string)
	}
	want := func(when string, u *user, unit, member, from string) {
		t.Helper()
		if m, f := proposed(u, unit); m != member || f != from {
			t.Errorf("%s: proposto %q di %q, atteso %q di %q", when, m, f, member, from)
		}
	}
	want("chi lavora nel reparto", clerk, office, head.member, "Area digitale")
	want("il capo che apre per il suo reparto", head, office, director.member, "Direzione clienti")
	want("nessun responsabile salendo", clerk, empty, "", "")
	want("nessuna unità", clerk, "", "", "")

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := testDB.Owner.Exec(t.Context(), sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`update members set access_until = now() - interval '1 day' where id = $1`, director.member)
	want("la direttrice non ha più accesso", head, office, top.member, "Assicurazioni")
	exec(`update members set access_until = null where id = $1`, director.member)

	e.admin.do("PUT", "/api/v1/admin/role-separation", map[string]any{"opener_may_sign": true}, http.StatusNoContent)
	want("chi apre può essere lo sponsor", head, office, head.member, "Area digitale")
	e.admin.do("PUT", "/api/v1/admin/role-separation", map[string]any{"opener_may_sign": false}, http.StatusNoContent)

	// La persona proposta si può indicare davvero: il server la accetta.
	head.do("POST", "/api/v1/demand/requests", map[string]any{"title": "App per i clienti", "unit_id": office, "sponsor_id": director.member}, http.StatusCreated)
}
