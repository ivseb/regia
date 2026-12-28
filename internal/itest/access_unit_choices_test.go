//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

// unitChoices sono le unità che la persona può scegliere come perimetro, con il rientro in elenco.
func unitChoices(u *user) string {
	u.t.Helper()
	var out []string
	for _, v := range cList(u.do("GET", "/api/v1/org/programs", nil, http.StatusOK)["units"]) {
		out = append(out, fmt.Sprintf("%v:%v", cObj(v)["depth"], cObj(v)["name"]))
	}
	return strings.Join(out, ",")
}

// Il perimetro propone a ciascuno le unità che lo riguardano; l'elenco intero resta a chi lavora sull'azienda.
// L'unica società non si propone mai: equivale a non scegliere.
func TestUnitChoicesFollowThePerson(t *testing.T) {
	e := newAdminEnv(t)
	unit := func(name, kind, parent, manager string) string {
		body := map[string]any{"name": name, "kind": kind}
		if parent != "" {
			body["parent_id"] = parent
		}
		if manager != "" {
			body["manager_id"] = manager
		}
		return e.admin.do("POST", "/api/v1/org/units", body, http.StatusCreated)["id"].(string)
	}
	join := func(unit string, u *user) {
		e.admin.do("PUT", "/api/v1/org/units/"+unit+"/members/"+u.member, map[string]any{"role": "member"}, http.StatusOK)
	}
	assign := func(unit string, u *user, only bool) {
		e.admin.do("POST", "/api/v1/org/units/"+unit+"/assignments", map[string]any{"role_id": e.roleID("editor"), "member_id": u.member,
			"only_this_unit": only, "reason": "Segue il reparto"}, http.StatusCreated)
	}
	people := map[string]*user{}
	// Tutti leggono l'intera organizzazione: non basta per avere l'elenco intero.
	for _, name := range []string{"capo", "membro", "vertice", "incaricata", "soloqui", "nessuno"} {
		people[name] = e.createMember(name, "viewer")
	}
	company := unit("Compagnia", "company", "", people["vertice"].member)
	digital := unit("Area digitale", "division", company, people["capo"].member)
	unit("App", "department", digital, "")
	claims := unit("Sinistri", "department", company, "")
	unit("Perizie", "department", claims, "")
	for name, u := range people {
		if name != "vertice" { // la guida già; iscriverla come membro le toglierebbe la responsabilità
			join(company, u)
		}
	}
	join(claims, people["membro"])
	assign(claims, people["incaricata"], false)
	assign(claims, people["soloqui"], true)

	const all = "0:Area digitale,1:App,0:Sinistri,1:Perizie"
	for name, want := range map[string]string{
		"capo": "0:Area digitale,1:App", "membro": "0:Sinistri", "vertice": all,
		"incaricata": "0:Sinistri,1:Perizie", "soloqui": "0:Sinistri", "nessuno": "",
	} {
		if got := unitChoices(people[name]); got != want {
			t.Errorf("%s: %q, atteso %q", name, got, want)
		}
	}
	for _, role := range []string{"finance", "portfolio_manager", "risk_manager", "compliance_officer", "auditor",
		"security_ops", "architect", "release_manager", "test_manager"} {
		if got := unitChoices(e.createMember("chi"+strings.ReplaceAll(role, "_", ""), role)); got != all {
			t.Errorf("%s: %q, atteso %q", role, got, all)
		}
	}
	if got := unitChoices(e.createMember("chiprova", "tester")); got != "" {
		t.Errorf("tester: %q, atteso nessuna scelta", got)
	}
	if got := unitChoices(e.admin); got != all {
		t.Errorf("amministratore: %q, atteso %q", got, all)
	}

	// Il perimetro è una scelta di elenco: i permessi restano quelli di prima.
	people["membro"].do("GET", "/api/v1/org/units", nil, http.StatusOK)

	// Con più società la società è una scelta vera, e sotto si rientra.
	unit("Consociata", "company", "", "")
	if got, want := unitChoices(e.admin), "0:Compagnia,1:Area digitale,2:App,1:Sinistri,2:Perizie,0:Consociata"; got != want {
		t.Errorf("più società: %q, atteso %q", got, want)
	}
}
