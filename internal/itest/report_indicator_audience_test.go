//go:build devtools

package itest

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

// Ognuno legge gli indicatori del suo lavoro: chi segue le richieste non trova vulnerabilità e pentest, chi segue la
// sicurezza sì. Chi configura li ha tutti nella configurazione; i dati riservati seguono il loro permesso.
func TestIndicatorsFollowThePersonsWork(t *testing.T) {
	e := newIndEnv(t)
	member := func(name string, roles ...string) *user {
		mail := name + "@" + e.slug + ".test"
		if _, err := tenant.AddMember(t.Context(), e.d, tenant.MemberInput{TenantSlug: e.slug, Email: mail, Name: name, Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
		return login(t, e.srv.URL, mail, testPassword)
	}
	keys := func(u *user, path string) []string {
		out := []string{}
		for _, it := range asList(u.do("GET", path, nil, http.StatusOK)["items"]) {
			out = append(out, asObj(it)["key"].(string))
		}
		slices.Sort(out)
		return out
	}
	editor, security, pmo := member("Scrive", "editor"), member("Sicurezza", "security_ops"), member("Portafoglio", "portfolio_manager")

	// Le vulnerabilità l'editor le può aprire, ma non sono il suo lavoro: negli indicatori non compaiono.
	if got := keys(editor, "/api/v1/indicators"); !slices.Equal(got, []string{"progetti_fuori_tolleranza"}) {
		t.Fatalf("chi scrive richieste: %v", got)
	}
	if got := keys(security, "/api/v1/indicators"); !slices.Contains(got, "critiche_aperte") || !slices.Contains(got, "pentest_scaduti") || slices.Contains(got, "requisiti_rilavorati") {
		t.Fatalf("chi segue la sicurezza: %v", got)
	}
	if got := keys(e.admin, "/api/v1/indicators"); len(got) != 10 {
		t.Fatalf("chi amministra: %v", got)
	}
	// «scope=all» è della configurazione: a chi non configura non apre niente di più.
	if got := keys(editor, "/api/v1/indicators?scope=all"); len(got) != 1 {
		t.Fatalf("scope=all per chi non configura: %v", got)
	}
	if got := keys(pmo, "/api/v1/indicators"); slices.Contains(got, "critiche_aperte") {
		t.Fatalf("il portafoglio: %v", got)
	}
	if got := keys(pmo, "/api/v1/indicators?scope=all"); len(got) != 10 {
		t.Fatalf("il portafoglio configura: %v", got)
	}
	// Il numero delle vulnerabilità resta a chi può leggerle, anche per chi configura.
	e.admin.do("POST", "/api/v1/indicators/critiche_aperte/compute", nil, http.StatusOK)
	if got := e.admin.do("GET", "/api/v1/indicators/critiche_aperte", nil, http.StatusOK); got["current"] == nil {
		t.Fatal("chi amministra legge il valore")
	}
	if got := pmo.do("GET", "/api/v1/indicators/critiche_aperte", nil, http.StatusOK); got["current"] != nil {
		t.Fatalf("senza il permesso il valore non si legge: %v", got["current"])
	}
	e.viewer.do("GET", "/api/v1/indicators/critiche_aperte", nil, http.StatusForbidden)

	// L'area si sceglie dall'elenco; senza area l'indicatore è di tutti.
	e.admin.do("PATCH", "/api/v1/indicators/requisiti_rilavorati", map[string]any{"area": "inventata"}, http.StatusUnprocessableEntity)
	e.admin.do("PATCH", "/api/v1/indicators/requisiti_rilavorati", map[string]any{"area": ""}, http.StatusOK)
	if got := keys(editor, "/api/v1/indicators"); !slices.Contains(got, "requisiti_rilavorati") {
		t.Fatalf("un indicatore di tutti: %v", got)
	}
	e.admin.do("PATCH", "/api/v1/indicators/requisiti_rilavorati", map[string]any{"enabled": false}, http.StatusOK)
	if got := keys(editor, "/api/v1/indicators"); slices.Contains(got, "requisiti_rilavorati") {
		t.Fatalf("un indicatore spento: %v", got)
	}
}

// Il riepilogo dice alle schede del cruscotto se c'è qualcosa da mostrare, e il monitoraggio non dà allarmi di altri.
func TestMonitoringShowsOnlyThePersonsAlarms(t *testing.T) {
	e := newIndEnv(t)
	mail := "scrive@" + e.slug + ".test"
	if _, err := tenant.AddMember(t.Context(), e.d, tenant.MemberInput{TenantSlug: e.slug, Email: mail, Name: "Scrive", Password: testPassword, Roles: []string{"editor"}}); err != nil {
		t.Fatal(err)
	}
	editor := login(t, e.srv.URL, mail, testPassword)
	e.sql(`insert into org_units (tenant_id, name, kind) values (app_tenant(), 'Alfa', 'team')`)
	compute := func() map[string]any {
		return curOf(t, e.admin.do("POST", "/api/v1/indicators/team_referente_sicurezza/compute", nil, http.StatusOK))
	}
	// Nessuno ha la funzione «referente di sicurezza»: l'organizzazione non la usa, non è un allarme.
	if c := compute(); c["status"] != "nodata" || c["note"] != "no_data" {
		t.Fatalf("funzione non usata: %v", c)
	}
	sum := editor.do("GET", "/api/v1/indicators/summary", nil, http.StatusOK)
	if sum["projects"] != false || sum["can_configure"] != false || indNum(sum["total"]) != indNum(sum["nodata"]) {
		t.Fatalf("niente da mostrare: %v", sum)
	}
	// Appena una persona l'ha, un team che ne è senza conta.
	e.sql(`update members set job_profile = 'referente_sicurezza' where id = $1::uuid`, e.ten.AdminMemberID)
	if c := compute(); c["status"] != "alert" || indNum(c["value"]) != 0 {
		t.Fatalf("team senza referente: %v", c)
	}
	alarms := func(u *user) int {
		return len(asList(u.do("GET", "/api/v1/monitoring", nil, http.StatusOK)["indicators"]))
	}
	if a, b := alarms(e.admin), alarms(editor); a != 1 || b != 0 {
		t.Fatalf("allarmi: chi amministra %d, chi scrive %d", a, b)
	}
	e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Rinnovo " + time.Now().Format("150405"), "template": "agile", "no_phases": true}, http.StatusCreated)
	if sum = editor.do("GET", "/api/v1/indicators/summary", nil, http.StatusOK); sum["projects"] != true {
		t.Fatalf("con un progetto il monitoraggio serve: %v", sum)
	}
}
