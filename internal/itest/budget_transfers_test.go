//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/migrations"
)

// Un trasferimento tra due aree non riguarda nessuna richiesta: finché si decide, quelle che ci sono restano come
// prima. Prima l'approvazione si agganciava alla più vecchia, che il suo team non poteva più modificare.
func TestTrasferimentoTraAreeNonToccaLeRichieste(t *testing.T) {
	e := newBudgetEnv(t, "btnr")
	period, ids := e.baseTree()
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
	e.decideInbox(e.area, "Trasferimento di stanziamento", "approved")
	if storia(id) != prima || fase() != st {
		t.Fatal("nemmeno dopo la decisione")
	}

	// Se invece sposta soldi di una richiesta, resta legato a quella e solo a quella.
	key, sua := e.request("La richiesta del trasferimento")
	nodo := e.alloc(e.dev, period, ids["dev"], map[string]any{"element_id": sua, "amount_cents": 1_000_000}, http.StatusCreated)["id"].(string)
	r = chiedi(nodo, ids["inf"])
	if r["status"] != "pending" || r["approval_element"] != key || r["approval"] != nil {
		t.Fatalf("trasferimento di una richiesta: %v", r)
	}
	if len(asList(scheda(sua)["approvals"])) != 1 || len(asList(scheda(id)["approvals"])) != 0 {
		t.Fatal("il trasferimento sta nella sua richiesta")
	}
	if got := titolo(sua, "Non si può", http.StatusUnprocessableEntity); got["code"] != "validation.element.in_approval" {
		t.Fatalf("la sua richiesta è in approvazione: %v", got)
	}
}

// I trasferimenti chiesti prima della correzione: le migrazioni 0371 e 0372 li staccano dalla richiesta estranea e non
// toccano decisioni e storia. Quello di una richiesta resta suo; quello approvato con condizioni, dove si leggono.
func TestMigrazioneTrasferimentiAgganciati(t *testing.T) {
	e := newBudgetEnv(t, "btmg")
	ctx := context.Background()
	period, ids := e.baseTree()
	_, estranea := e.request("Estranea")
	key, sua := e.request("Sua")
	nodo := e.alloc(e.dev, period, ids["dev"], map[string]any{"element_id": sua, "amount_cents": 1_000_000}, http.StatusCreated)["id"].(string)
	req := func(from, to string) string {
		return e.fin.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": from, "to_allocation_id": to, "amount_cents": 100_000, "reason": "Spostamento"}, http.StatusCreated)["approval_request_id"].(string)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := e.d.Owner.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	el := func(reqID string) (out string) {
		if err := e.d.Owner.QueryRow(ctx, `select coalesce(element_id::text, title) from approval_requests where id = $1`, reqID).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	attesa, condizioni, legata := req(ids["dev"], ids["inf"]), req(ids["inf"], ids["dev"]), req(nodo, ids["inf"])
	// Come erano prima: agganciati alla richiesta estranea, con la riga nella sua storia e l'avviso che la apre.
	for _, id := range []string{attesa, condizioni} {
		exec(`update approval_requests set element_id = $2, title = '' where id = $1`, id, estranea)
		exec(`insert into activities (tenant_id, element_id, kind, field_key, added) values ($1, $2, 'approval', 'requested', jsonb_build_object('request_id', $3::text))`, e.tenantID, estranea, id)
		exec(`update notifications set element_id = $2, payload = payload - 'title' where kind = 'approval' and payload->>'request_id' = $1`, id, estranea)
	}
	exec(`update approval_requests set status = 'approved_with_conditions' where id = $1`, condizioni)
	exec(`update approval_steps set decision = 'approved_with_conditions' where request_id = $1`, condizioni)
	exec(`insert into approval_conditions (tenant_id, request_id, step_id, ordinal, text) select tenant_id, request_id, id, 1, 'Una condizione' from approval_steps where request_id = $1`, condizioni)
	impronta := func() (s string) {
		if err := e.d.Owner.QueryRow(ctx, `select md5(string_agg(x, '|' order by x)) from (
			select st::text as x from approval_steps st where st.tenant_id = $1 union all select a::text from activities a where a.tenant_id = $1
			union all select l::text from audit_log l where l.tenant_id = $1) t`, e.tenantID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	prima := impronta()
	for _, f := range []string{"0371_trasferimenti_senza_richiesta.sql", "0372_trasferimenti_avvisi_e_condizioni.sql"} {
		b, err := migrations.FS.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		sql := string(b)
		exec(sql[strings.Index(sql, "update "):]) // i dati; la struttura c'è già
	}
	if impronta() != prima {
		t.Fatal("decisioni, storia e audit non si toccano")
	}
	if el(attesa) != "Sviluppo → Infrastruttura" || el(condizioni) != estranea || el(legata) != sua {
		t.Fatalf("dopo la migrazione: %s %s %s (%s)", el(attesa), el(condizioni), el(legata), key)
	}
	var avvisi int
	if err := e.d.Owner.QueryRow(ctx, `select count(*) from notifications where payload->>'request_id' = $1 and element_id is null and payload->>'title' = 'Sviluppo → Infrastruttura'`, attesa).Scan(&avvisi); err != nil || avvisi != 1 {
		t.Fatalf("l'avviso dice quale trasferimento è: %d %v", avvisi, err)
	}
	// E si decide da dove si decidono gli altri.
	e.decideInbox(e.area, "Trasferimento di stanziamento", "approved")
}
