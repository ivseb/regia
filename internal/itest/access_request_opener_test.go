//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// openerBudget prepara un budget sulla richiesta e lo manda in approvazione con chi cura la finanza; restituisce il
// nome dell'approvazione.
func openerBudget(e *ondataEnv, key, year string) string {
	e.t.Helper()
	fy := e.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": year, "start_date": year + "-01-01", "end_date": year + "-12-31"}, http.StatusCreated)["id"]
	var cat any
	for _, c := range e.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		if m := c.(map[string]any); m["code"] == "CONS" {
			cat = m["id"]
		}
	}
	b := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy,
		"lines": []map[string]any{{"cost_category_id": cat, "amount_cents": 3_500_000}}}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	return "Budget " + year + " · v1"
}

// inboxStep cerca il passo nella casella della persona; vuoto se non c'è.
func inboxStep(u *user, stage string) string {
	for _, it := range u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["stage"] == stage {
			return m["step_id"].(string)
		}
	}
	return ""
}

// Chi apre una richiesta non ne è lo sponsor e non ne approva il budget, nemmeno quando lo prepara e lo invia un
// altro. Se l'organizzazione lo permette fa entrambe le cose, anche per ciò che ha inviato lui.
func TestOpenerDoesNotApproveOwnRequest(t *testing.T) {
	e := newOndataEnv(t, "opener")
	refused := func(method, path string, body map[string]any) {
		t.Helper()
		if r := e.dm.doRaw(method, path, body); r.status != http.StatusUnprocessableEntity || !strings.Contains(r.body, "validation.sponsor_opener") {
			t.Fatalf("%s %s: %d %s", method, path, r.status, r.body)
		}
	}
	// Non si nomina quando apre la richiesta, né dopo; nemmeno chi amministra nomina chi l'ha aperta.
	refused("POST", "/api/v1/demand/requests", map[string]any{"title": "Mi approvo da solo", "sponsor_id": e.dm.member})
	key, id := e.request("Archivio digitale", 4_000_000)
	refused("PUT", "/api/v1/elements/"+key+"/stakeholders/sponsor", map[string]any{"member_id": e.dm.member, "reason": "faccio io"})
	if r := e.admin.doRaw("PUT", "/api/v1/elements/"+key+"/stakeholders/sponsor", map[string]any{"member_id": e.dm.member, "reason": "faccia lui"}); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("chi amministra nomina chi ha aperto: %d %s", r.status, r.body)
	}

	// Sponsor da prima della regola, o messo da una regola del processo: il budget inviato da un altro non lo firma.
	e.tx(func(tx pgx.Tx) error {
		return engine.SetStakeholder(t.Context(), tx, engine.Actor{MemberID: e.admin.member, Permissions: []string{"*"}}, id, "sponsor", e.dm.member, "", true)
	})
	stage := openerBudget(e, key, "2031")
	if s := inboxStep(e.dm, stage); s != "" {
		t.Fatal("il budget della propria richiesta non sta nella casella di chi l'ha aperta")
	}
	var step map[string]any
	for _, a := range e.approvals(e.dm, key) {
		if a["stage"] == stage {
			step = a["steps"].([]any)[0].(map[string]any)
		}
	}
	if step == nil || step["can_decide"] == true || step["not_you"] != "opened" {
		t.Fatalf("la scheda dice perché non firma: %v", step)
	}
	decide := "/api/v1/approvals/steps/" + step["id"].(string) + "/decision"
	yes := map[string]any{"decision": "approved"}
	if r := e.dm.doRaw("POST", decide, yes); r.status != http.StatusForbidden || !strings.Contains(r.body, "separazione dei compiti") {
		t.Fatalf("chi ha aperto approva il budget: %d %s", r.status, r.body)
	}
	stuck := false
	for _, it := range e.admin.do("GET", "/api/v1/approvals/open", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		stuck = stuck || m["stage"] == stage && m["why"] == "nobody"
	}
	if !stuck {
		t.Fatal("l'approvazione che nessuno può decidere non risulta ferma")
	}

	// L'organizzazione lo permette: solo chi amministra lo sceglie, e la scelta sui ruoli incompatibili non cambia.
	e.dm.do("PUT", "/api/v1/admin/role-separation", map[string]any{"opener_may_sign": true}, http.StatusForbidden)
	e.admin.do("PUT", "/api/v1/admin/role-separation", map[string]any{"mode": "block"}, http.StatusNoContent)
	e.admin.do("PUT", "/api/v1/admin/role-separation", map[string]any{"opener_may_sign": true}, http.StatusNoContent)
	if s := e.admin.do("GET", "/api/v1/admin/role-separation", nil, http.StatusOK); s["opener_may_sign"] != true || s["mode"] != "block" {
		t.Fatalf("scelta salvata: %v", s)
	}
	if inboxStep(e.dm, stage) == "" {
		t.Fatal("permesso, il budget arriva a chi ha aperto la richiesta")
	}
	e.dm.do("POST", decide, yes, http.StatusNoContent)

	// Prepara, invia e approva tutto da sé: la richiesta che manda in approvazione arriva a lui.
	own := e.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Faccio tutto io", "sponsor_id": e.dm.member}, http.StatusCreated)
	if own["reporter_id"] != e.dm.member {
		t.Fatalf("richiesta aperta da: %v", own["reporter_id"])
	}
}

// Il preparatore del budget che ha anche aperto la richiesta lo firma solo dove è permesso.
func TestOpenerPreparesAndSignsWhenAllowed(t *testing.T) {
	e := newOndataEnv(t, "openerall")
	e.admin.do("PUT", "/api/v1/admin/role-separation", map[string]any{"opener_may_sign": true}, http.StatusNoContent)
	r := e.fin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Laboratorio", "sponsor_id": e.fin.member}, http.StatusCreated)
	stage := openerBudget(e, r["key"].(string), "2032")
	step := inboxStep(e.fin, stage)
	if step == "" {
		t.Fatal("il budget preparato, inviato e da firmare non è nella casella")
	}
	e.admin.do("PUT", "/api/v1/admin/role-separation", map[string]any{"opener_may_sign": false}, http.StatusNoContent)
	e.fin.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)
	e.admin.do("PUT", "/api/v1/admin/role-separation", map[string]any{"opener_may_sign": true}, http.StatusNoContent)
	e.fin.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
}
