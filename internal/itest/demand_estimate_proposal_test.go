//go:build devtools

package itest

import (
	"net/http"
	"slices"
	"testing"
)

// TestEstimateProposalIsDecidedByWhoFollowsTheRequest: chi verifica la stima e non è d'accordo propone la sua; la trova
// fra le cose da fare chi ha in carico la richiesta, che la usa o tiene quella di prima.
func TestEstimateProposalIsDecidedByWhoFollowsTheRequest(t *testing.T) {
	e := newDpEnv(t, "estprop")
	admin, checker, owner := e.users["admin"], e.users["membro"], e.users["sponsor"]
	id, summary := openRequest(e)
	base := "/api/v1/demand/requests/" + id
	admin.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": false}, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+id+"/stakeholders/it_contact", map[string]any{"member_id": checker.member}, http.StatusOK)
	admin.do("PUT", "/api/v1/work/elements/"+id+"/assignee", map[string]any{"member_id": owner.member}, http.StatusOK)
	if _, err := testDB.Owner.Exec(t.Context(), `update elements set is_draft = false where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	todo := func(u *user, kind string) map[string]any {
		t.Helper()
		return rowWith(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["requests"], "kind", kind)
	}
	check := func(u *user) map[string]any { t.Helper(); return summary(u)["estimate_check"].(map[string]any) }
	propose := func(u *user, body map[string]any, want int) {
		t.Helper()
		u.do("PUT", base+"/estimate-proposal", body, want)
	}
	noted := func(u *user, event string) bool {
		return slices.ContainsFunc(u.notes(), func(n map[string]any) bool { p, _ := n["payload"].(map[string]any); return p["event"] == event })
	}

	// Appena ha il ruolo, chi verifica la stima la trova fra le cose da fare; gli altri no.
	if it := todo(checker, "estimate_verify"); it == nil || it["amount_cents"].(float64) != 500_000 {
		t.Fatal(it)
	}
	if todo(owner, "estimate_verify") != nil {
		t.Fatal("la verifica non tocca a chi ha in carico la richiesta")
	}

	mine := map[string]any{"low_cents": 700_000, "high_cents": 900_000, "reason": "Manca il servizio nuovo"}
	propose(owner, mine, http.StatusForbidden)
	propose(checker, map[string]any{"high_cents": 900_000, "reason": " "}, http.StatusUnprocessableEntity)
	propose(checker, map[string]any{"high_cents": 0, "reason": "Boh"}, http.StatusUnprocessableEntity)
	propose(checker, map[string]any{"high_cents": 500_000, "reason": "Uguale"}, http.StatusUnprocessableEntity)
	propose(checker, map[string]any{"low_cents": 950_000, "high_cents": 900_000, "reason": "Al contrario"}, http.StatusUnprocessableEntity)
	propose(checker, mine, http.StatusNoContent)
	if todo(checker, "estimate_verify") != nil {
		t.Fatal("chi ha proposto ha finito")
	}
	if it := todo(owner, "estimate_decide"); it == nil || it["by"] != "Membro" || it["note"] != "Manca il servizio nuovo" || it["amount_cents"].(float64) != 900_000 {
		t.Fatal(it)
	}
	if !noted(owner, "estimate_proposed") {
		t.Fatal(owner.notes())
	}
	if m := missing(summary(owner), "estimate_proposal"); m == nil || m["mine"] != true {
		t.Fatal(m)
	}

	// Chi propone non decide su sé stesso; per tenere la stima di prima serve il motivo.
	answer := func(u *user, body map[string]any, want int) {
		t.Helper()
		u.do("PUT", base+"/estimate-proposal/answer", body, want)
	}
	yes := map[string]any{"accept": true, "low_cents": 700_000, "high_cents": 900_000}
	answer(checker, yes, http.StatusForbidden)
	answer(owner, map[string]any{"accept": true, "high_cents": 800_000}, http.StatusConflict)
	answer(owner, map[string]any{"low_cents": 700_000, "high_cents": 900_000}, http.StatusUnprocessableEntity)
	answer(owner, map[string]any{"low_cents": 700_000, "high_cents": 900_000, "reason": "Il tetto è questo"}, http.StatusNoContent)
	if p := check(checker)["proposal"].(map[string]any); p["declined"] != "Il tetto è questo" || !noted(checker, "estimate_declined") {
		t.Fatal(p)
	}
	// Detto di no, non si continua a chiedere.
	if todo(checker, "estimate_verify") != nil || todo(owner, "estimate_decide") != nil || missing(summary(admin), "estimate_check") != nil {
		t.Fatal("dopo la risposta la stima non aspetta nessuno")
	}

	// Una proposta nuova si può ritirare, e quella accettata diventa la stima, già verificata.
	propose(checker, mine, http.StatusNoContent)
	owner.do("DELETE", base+"/estimate-proposal", nil, http.StatusForbidden)
	checker.do("DELETE", base+"/estimate-proposal", nil, http.StatusNoContent)
	if todo(checker, "estimate_verify") == nil {
		t.Fatal("ritirata la proposta, la stima è di nuovo da verificare")
	}
	propose(checker, mine, http.StatusNoContent)
	answer(owner, yes, http.StatusNoContent)
	if c := check(owner); c["verified"] != true || c["by"] != "Membro" || c["proposal"] != nil || !noted(checker, "estimate_accepted") {
		t.Fatal(c)
	}
	d := admin.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["demand"].(map[string]any)
	if d["estimate_low_cents"].(float64) != 700_000 || d["estimate_high_cents"].(float64) != 900_000 {
		t.Fatal(d)
	}

	// Se la stima cambia, la proposta fatta su quella di prima non vale più.
	propose(checker, map[string]any{"high_cents": 1_000_000, "reason": "Servono i test"}, http.StatusNoContent)
	admin.do("PATCH", base, map[string]any{"estimate_high_cents": 950_000}, http.StatusNoContent)
	if c := check(checker); c["proposal"] != nil || c["mine"] != true {
		t.Fatal(c)
	}
}
