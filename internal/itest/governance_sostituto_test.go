package itest

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// F84 (simulazione Voltaria): lo sponsor nomina un sostituto e il sostituto decide il budget che ha preparato lui.
//
// Il motore di approvazione ha già la separazione dei compiti (approval.excludedSQL, mayDecideWhy): chi ha INVIATO la
// richiesta (approval_requests.requested_by) non decide nessun passo, nemmeno da sostituto. Il controllo guarda però
// solo chi ha inviato, non chi ha creato il budget (budgets.created_by): se il budget lo prepara uno e lo invia un altro,
// il preparatore da sostituto decideva. Ora la finanza registra i «preparatori» del budget (approval.RegisterPreparers):
// chi ha preparato il budget non lo decide, né direttamente né da sostituto; lo decide lo sponsor.
func TestSostitutoNonDecideIlBudgetInviatoDaLui(t *testing.T) {
	e := newOndataEnv(t, "sostbud")
	key, _ := e.request("Gestione documentale", 4_000_000)
	fy := e.fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31"}, http.StatusCreated)["id"].(string)
	cats := map[string]string{}
	for _, c := range e.fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		m := c.(map[string]any)
		cats[m["code"].(string)] = m["id"].(string)
	}
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }
	// Lo sponsor si assenta e nomina chi cura la finanza.
	e.sponsor.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": e.fin.member, "scope": "approvals", "from": day(0), "to": day(3), "note": "ferie"}, http.StatusCreated)

	stepOf := func(u *user, stage string) string {
		t.Helper()
		for _, it := range u.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
			if m := it.(map[string]any); m["stage"] == stage {
				return m["step_id"].(string)
			}
		}
		t.Fatalf("nessun passo %q nella posta", stage)
		return ""
	}

	// 1. Il sostituto prepara E invia il budget: da sostituto non lo decide (chi ha chiesto non decide).
	b := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy,
		"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 3_500_000}}}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	step := stepOf(e.sponsor, "Budget 2026 · v1")
	e.fin.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusForbidden)

	// 2. Il sostituto prepara il budget ma lo invia un altro (qui l'amministratore, dopo il ritiro):
	// il preparatore da sostituto non lo decide (F84); lo decide lo sponsor.
	e.fin.do("POST", "/api/v1/approvals/requests/"+approvalOf(t, e, key)+"/withdraw", map[string]any{"reason": "da rimandare"}, http.StatusNoContent)
	e.admin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	step = stepOf(e.sponsor, "Budget 2026 · v1")
	r := e.fin.doRaw("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"})
	if r.status != http.StatusForbidden || !strings.Contains(r.body, "separazione dei compiti") {
		t.Fatalf("il preparatore non decide da sostituto: %d %s", r.status, r.body)
	}
	// Nella posta del sostituto il passo non risulta decidibile e dice perché.
	for _, it := range e.fin.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["step_id"] == step {
			t.Fatalf("il passo non sta nella posta di chi ha preparato il budget: %v", m)
		}
	}
	e.sponsor.do("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
}

func approvalOf(t *testing.T, e *ondataEnv, key string) string {
	t.Helper()
	for _, a := range e.approvals(e.admin, key) {
		if a["status"] == "pending" {
			return a["id"].(string)
		}
	}
	t.Fatal("nessuna approvazione aperta")
	return ""
}
