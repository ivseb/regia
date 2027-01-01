//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Il business non vede il progetto, che è riservato: i soldi che chiede vanno alla firma lo stesso.
func TestMoneyAskOnAProjectTheBusinessCannotSee(t *testing.T) {
	e := newMoneyEnv(t, "mnv")
	e.admin.do("PUT", "/api/v1/elements/"+e.prjID+"/confidential", map[string]any{"on": true, "members": []string{e.pm.member}}, http.StatusOK)
	// I soldi sono sulla richiesta; la versione e chi la aspetta riguardano anche il progetto nascosto.
	e.decides(moreBudget(), http.StatusOK)
	if a := e.ask(e.sponsor, e.req); a["status"] != "submitted" || a["blocked"] != nil {
		t.Fatalf("la domanda parte: %v", a)
	}
	e.signsBudget("approved", "Va bene")
	if got := e.approved(); got != 9_000_000+moreMoney {
		t.Fatalf("il progetto ha i soldi: %d", got)
	}
	e.hears("chi guida il progetto", e.pm, "money_granted", moreMoney, "Va bene")
}

// Una parte annullata dal suo processo segue la firma dei soldi: se il budget torna indietro aspetta, se è respinto torna dov'era.
func TestChangeWithMoneyDecidesTheScopeToo(t *testing.T) {
	e := newMoneyEnv(t, "mcp")
	e.role(e.prjID, "sponsor", e.sponsor.member)
	part := e.pm.do("POST", "/api/v1/projects/"+e.prj+"/items", map[string]any{"kind": "work_package", "title": "Sportello", "delivery_mode": "waterfall"}, http.StatusCreated)["id"].(string)
	// La parte nuova entra nella baseline con il sì di chi firma le variazioni.
	for _, a := range asList(e.admin.do("GET", "/api/v1/elements/"+e.prj, nil, http.StatusOK)["approvals"]) {
		for _, st := range asList(asObj(a)["steps"]) {
			if asObj(st)["decision"] == "pending" {
				e.admin.do("POST", "/api/v1/approvals/steps/"+asObj(st)["id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": "Serve"}, http.StatusNoContent)
			}
		}
	}
	state := func() any { return e.pm.do("GET", "/api/v1/plan-items/"+part, nil, http.StatusOK)["state"] }
	before := state()
	e.admin.do("POST", "/api/v1/elements/"+part+"/transitions", map[string]any{"to": "Annullato", "comment": "Non serve"}, http.StatusOK)
	// La variazione nata da sola lascia il posto a quella che chiede anche meno soldi.
	e.pm.do("POST", "/api/v1/change-requests/"+e.changes()[0]["id"].(string)+"/withdraw", nil, http.StatusOK)
	cr := e.change(8_000_000, "", http.StatusCreated)
	if cr["status"] != "pending" {
		t.Fatalf("la variazione aspetta la firma dei soldi: %v", cr)
	}
	e.admin.do("POST", "/api/v1/approvals/requests/"+cr["approval_request_id"].(string)+"/withdraw", map[string]any{"reason": "Da rivedere"}, http.StatusNoContent)
	if got := state(); got != "Annullato" {
		t.Fatalf("da inviare non è un no: %v", got)
	}
	e.pm.do("POST", "/api/v1/change-requests/"+cr["id"].(string)+"/submit", map[string]any{}, http.StatusOK)
	e.signsBudget("rejected", "Lo sportello serve")
	if got := state(); got != before {
		t.Fatalf("respinti i soldi la parte torna com'era: %v invece di %v", got, before)
	}
}
