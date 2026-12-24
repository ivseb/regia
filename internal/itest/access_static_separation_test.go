//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Due ruoli dichiarati incompatibili non stanno sulla stessa persona negli stessi ambiti: di partenza
// l'incarico si crea con un avviso (nella risposta e nel registro); se l'organizzazione lo chiede si
// blocca, e chi amministra passa solo d'ufficio, con il motivo.
func TestStaticSeparation(t *testing.T) {
	e := newAdminEnv(t)
	adm := e.admin
	ctx := context.Background()
	role := func(name string) string {
		return adm.do("POST", "/api/v1/admin/roles", map[string]any{"name": name, "description": "", "permissions": []string{"element.read"}}, http.StatusCreated)["id"].(string)
	}
	dev, tester := role("Sviluppo interno"), role("Collaudo interno")
	unit := func(name, parent string) string {
		return adm.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department", "parent_id": parent}, http.StatusCreated)["id"].(string)
	}
	direction := unit("Direzione", "")
	teamA, teamB := unit("Team A", direction), unit("Team B", direction)
	subA := unit("Sottoteam A", teamA)
	mario, anna := e.createMember("mario"), e.createMember("anna")
	assign := func(unitID, roleID, member, reason string, want int) map[string]any {
		return adm.do("POST", "/api/v1/org/units/"+unitID+"/assignments", map[string]any{"role_id": roleID, "member_id": member, "reason": reason}, want)
	}
	warnings := func(m map[string]any) []any { return asList(m["warnings"]) }

	// Senza ruoli dichiarati incompatibili nessun avviso.
	assign(teamA, dev, mario.member, "Sviluppa il core", http.StatusCreated)
	if w := warnings(assign(teamB, tester, anna.member, "Collauda", http.StatusCreated)); len(w) != 0 {
		t.Fatalf("avvisi senza incompatibilità: %v", w)
	}
	adm.do("PUT", "/api/v1/admin/roles/"+dev+"/incompatible", map[string]any{"role_ids": []string{tester}}, http.StatusNoContent)
	sep := adm.do("GET", "/api/v1/admin/role-separation", nil, http.StatusOK)
	if sep["mode"] != "warn" || len(asList(sep["pairs"])) != 1 {
		t.Fatalf("regola di partenza: %v", sep)
	}

	// Anche il titolare per appartenenza a una sotto-unità compare nell'anteprima.
	adm.do("PUT", "/api/v1/org/units/"+subA+"/members/"+mario.member, map[string]any{"role": "member"}, http.StatusOK)
	holder := map[string]any{"role_id": tester, "holder_unit_id": teamA, "holder_include_sub": true}
	if w := warnings(adm.do("POST", "/api/v1/org/units/"+teamA+"/assignments/preview", holder, http.StatusOK)); len(w) != 1 {
		t.Fatalf("manca l'incompatibilità della sotto-unità titolare: %v", w)
	}

	// Avviso di partenza: anteprima e incarico con l'avviso; il registro lo riporta.
	in := map[string]any{"role_id": tester, "member_id": mario.member, "reason": "Collauda il core"}
	pv := adm.do("POST", "/api/v1/org/units/"+teamA+"/assignments/preview", in, http.StatusOK)
	if len(asList(pv["warnings"])) != 1 || pv["blocked"] != false {
		t.Fatalf("anteprima: %v", pv)
	}
	res := adm.do("POST", "/api/v1/org/units/"+teamA+"/assignments", in, http.StatusCreated)
	w := warnings(res)
	if len(w) != 1 || asObj(asObj(w[0])["params"])["role"] != "Collaudo interno" || asObj(asObj(w[0])["params"])["other"] != "Sviluppo interno" {
		t.Fatalf("avviso nella risposta: %v", res)
	}
	var logged string
	if err := testDB.Owner.QueryRow(ctx, `select payload::text from audit_log where entity_id = $1 and action = 'assignment.create'`, res["id"]).Scan(&logged); err != nil || !strings.Contains(logged, "separation_warnings") {
		t.Fatalf("avviso nel registro: %v %s", err, logged)
	}

	// Ambiti che si comprendono (sotto-unità) si sovrappongono; ambiti separati no.
	if w := warnings(assign(subA, tester, mario.member, "Collauda anche il sottoteam", http.StatusCreated)); len(w) != 1 {
		t.Fatalf("sotto-unità dell'ambito: %v", w)
	}
	anna2 := e.createMember("anna2")
	assign(teamA, dev, anna2.member, "Sviluppa", http.StatusCreated)
	if w := warnings(assign(teamB, tester, anna2.member, "Collauda un altro team", http.StatusCreated)); len(w) != 0 {
		t.Fatalf("ambiti non sovrapposti: %v", w)
	}

	// Blocco: l'incarico che metterebbe insieme i due ruoli è rifiutato, con i nomi.
	adm.do("PUT", "/api/v1/admin/role-separation", map[string]any{"mode": "block"}, http.StatusNoContent)
	luca := e.createMember("luca")
	assign(teamA, dev, luca.member, "Sviluppa", http.StatusCreated)
	r := adm.doRaw("POST", "/api/v1/org/units/"+teamA+"/assignments", map[string]any{"role_id": tester, "member_id": luca.member, "reason": "Collauda"})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.separation.blocked") || !strings.Contains(r.body, "Sviluppo interno") || !strings.Contains(r.body, "Collaudo interno") {
		t.Fatalf("incarico in blocco: %d %s", r.status, r.body)
	}
	pv = adm.do("POST", "/api/v1/org/units/"+teamA+"/assignments/preview", map[string]any{"role_id": tester, "member_id": luca.member, "reason": "Collauda"}, http.StatusOK)
	if pv["blocked"] != true || pv["can_override"] != true {
		t.Fatalf("anteprima in blocco: %v", pv)
	}
	// Un ambito diverso passa anche in blocco.
	if w := warnings(assign(teamB, tester, luca.member, "Collauda un altro team", http.StatusCreated)); len(w) != 0 {
		t.Fatalf("ambito non sovrapposto in blocco: %v", w)
	}
	// Chi amministra passa d'ufficio, con il motivo: resta nel registro dell'incarico.
	adm.withReason("POST", "/api/v1/org/units/"+teamA+"/assignments", map[string]any{"role_id": tester, "member_id": luca.member, "reason": "Collauda"},
		"Squadra ridotta, ferie a luglio", http.StatusCreated)
	var override string
	if err := testDB.Owner.QueryRow(ctx, `select payload::text from audit_log where action = 'assignment.create' and payload->>'separation_override' is not null and tenant_id = $1`, e.ten.TenantID).Scan(&override); err != nil || !strings.Contains(override, "Squadra ridotta") {
		t.Fatalf("passaggio d'ufficio nel registro: %v %s", err, override)
	}

	// Anche i ruoli d'organizzazione: blocco con i nomi, d'ufficio con il motivo.
	paolo := e.createMember("paolo")
	adm.do("POST", "/api/v1/admin/roles/"+dev+"/assignments", map[string]any{"member_id": paolo.member}, http.StatusCreated)
	r = adm.doRaw("POST", "/api/v1/admin/roles/"+tester+"/assignments", map[string]any{"member_id": paolo.member})
	if r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.separation.blocked") || !strings.Contains(r.body, "Collaudo interno") {
		t.Fatalf("ruolo d'organizzazione in blocco: %d %s", r.status, r.body)
	}
	adm.withReason("POST", "/api/v1/admin/roles/"+tester+"/assignments", map[string]any{"member_id": paolo.member}, "Sostituisce il collega", http.StatusCreated)

	// Tornando all'avviso, un ruolo d'organizzazione incompatibile si assegna e porta l'avviso.
	adm.do("PUT", "/api/v1/admin/role-separation", map[string]any{"mode": "warn"}, http.StatusNoContent)
	chiara := e.createMember("chiara")
	adm.do("POST", "/api/v1/admin/roles/"+dev+"/assignments", map[string]any{"member_id": chiara.member}, http.StatusCreated)
	res = adm.do("POST", "/api/v1/admin/roles/"+tester+"/assignments", map[string]any{"member_id": chiara.member}, http.StatusCreated)
	if len(warnings(res)) != 1 {
		t.Fatalf("avviso sul ruolo d'organizzazione: %v", res)
	}
}
