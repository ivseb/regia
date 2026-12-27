//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Un trasferimento tra due aree non riguarda nessuna richiesta: finché si decide, quelle che ci sono restano come
// prima. Prima l'approvazione si agganciava alla più vecchia, che il suo team non poteva più modificare.
func TestTransferBetweenAreasLeavesRequests(t *testing.T) {
	e := newBudgetEnv(t, "btnr")
	period, ids := e.baseTree()
	e.approveTransfersAbove(50_000)
	_, id := e.request("Una richiesta che non c'entra")
	storia := func(elID string) (n int) {
		if err := e.d.Owner.QueryRow(context.Background(), `select count(*) from activities where element_id = $1 and kind in ('approval', 'meeting')`, elID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	scheda := func(elID string) map[string]any {
		return e.admin.do("GET", "/api/v1/elements/"+elID, nil, http.StatusOK)
	}
	// Il team della richiesta: una persona qualunque, senza i poteri dell'amministratore.
	titolo := func(elID, s string, want int) map[string]any {
		return e.team.do("PATCH", "/api/v1/elements/"+elID, map[string]any{"version": asObj(scheda(elID)["element"])["version"], "title": s}, want)
	}
	chiedi := func(from, to string) map[string]any {
		return e.fin.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": from, "to_allocation_id": to, "amount_cents": 100_000, "reason": "Spostamento"}, http.StatusCreated)
	}
	fase := func() any { return asObj(scheda(id)["element"])["state_key"] }
	prima, st := storia(id), fase()
	r := chiedi(ids["dev"], ids["inf"])
	if r["status"] != "pending" || r["approval_element"] != nil {
		t.Fatalf("trasferimento tra due aree: %v", r)
	}
	titolo(id, "La modifica il team", http.StatusOK)
	if len(asList(scheda(id)["approvals"])) != 0 || storia(id) != prima || fase() != st {
		t.Fatal("la richiesta che non c'entra non porta niente del trasferimento")
	}
	e.decideInbox(e.admin, "Spostamento di budget", "approved")
	if storia(id) != prima || fase() != st {
		t.Fatal("nemmeno dopo la decisione")
	}

	// Se invece sposta soldi di una richiesta, resta legato a quella e solo a quella.
	key, hers := e.request("La richiesta del trasferimento")
	nodo := e.alloc(e.dev, period, ids["dev"], map[string]any{"element_id": hers, "amount_cents": 1_000_000}, http.StatusCreated)["id"].(string)
	r = chiedi(nodo, ids["inf"])
	if r["status"] != "pending" || r["approval_element"] != key || r["approval"] != nil {
		t.Fatalf("trasferimento di una richiesta: %v", r)
	}
	if len(asList(scheda(hers)["approvals"])) != 1 || len(asList(scheda(id)["approvals"])) != 0 {
		t.Fatal("il trasferimento sta nella sua richiesta")
	}
	if got := titolo(hers, "Non si può", http.StatusUnprocessableEntity); got["code"] != "validation.element.in_approval" {
		t.Fatalf("la sua richiesta è in approvazione: %v", got)
	}
}
