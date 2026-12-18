//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// Ritorno alla richiesta: una valutazione del progetto dice «così non si può», il PM riporta la richiesta al
// business, il business decide dal portale (le tre strade) e la chiusura restituisce il budget non impegnato
// con un movimento «return» tracciato.

// ritornoCoppia crea una richiesta e un progetto collegati, con la richiesta «In esecuzione» e uno stanziamento
// di 30.000 € per il progetto sotto Sviluppo. Restituisce chiavi e id.
func (e *budgetEnv) ritornoCoppia(title string, period, devNode string) (reqKey, reqID, prjKey, prjID, alloc string) {
	e.t.Helper()
	reqKey, reqID = e.request(title)
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto " + title, "template": "mixed"}, http.StatusCreated)
	prjKey, prjID = p["key"].(string), p["id"].(string)
	ctx := context.Background()
	if _, err := e.d.Owner.Exec(ctx, `insert into project_requests (tenant_id, project_id, request_id) values ($1, $2, $3)`, e.tenantID, prjID, reqID); err != nil {
		e.t.Fatal(err)
	}
	// La richiesta è già in esecuzione (si salta la catena di approvazioni, che qui non è in prova).
	if _, err := e.d.Owner.Exec(ctx, `update elements e set state_id = o.id from element_types t, options o
		where e.id = $1 and t.id = e.type_id and t.tenant_id = e.tenant_id and o.tenant_id = e.tenant_id and o.option_set_id = t.state_set_id and o.name = 'In esecuzione'`, reqID); err != nil {
		e.t.Fatal(err)
	}
	if got := e.statoDi(reqKey); got != "In esecuzione" {
		e.t.Fatalf("stato della richiesta: %q", got)
	}
	alloc = e.alloc(e.dev, period, devNode, map[string]any{"element_id": prjID, "amount_cents": 3_000_000}, http.StatusCreated)["id"].(string)
	return
}

func (e *budgetEnv) speso(elementID string, cents int64) {
	e.t.Helper()
	if _, err := e.d.Owner.Exec(context.Background(), `insert into cost_rollups (tenant_id, element_id, period, cost_category_id, kind, amount_base_cents)
		values ($1, $2, '2026-03-01', $3, 'actual', $4)`, e.tenantID, elementID, e.categories()["PERS"], cents); err != nil {
		e.t.Fatal(err)
	}
}

func codiceErrore(r rawResp) string {
	var p struct{ Code string }
	_ = json.Unmarshal([]byte(r.body), &p)
	return p.Code
}

func TestRitornoAllaRichiesta(t *testing.T) {
	e := newBudgetEnv(t, "rit")
	period, ids := e.baseTree()
	reqKey, reqID, prjKey, prjID, alloc := e.ritornoCoppia("Portale clienti", period, ids["dev"])
	e.speso(prjID, 1_000_000)

	// Impostazione: nelle organizzazioni nuove c'è «Da ridecidere»; una fase inesistente si rifiuta.
	st := e.admin.do("GET", "/api/v1/demand/settings", nil, http.StatusOK)
	if st["configured"] != true || st["effective_phase"] != "Da ridecidere" {
		t.Fatalf("impostazioni: %v", st)
	}
	if c := codiceErrore(e.admin.doRaw("PUT", "/api/v1/demand/settings", map[string]any{"return_phase": "Non c'è"})); c != "validation.ritorno.phase_unknown" {
		t.Fatalf("fase sconosciuta: %q", c)
	}
	e.team.do("PUT", "/api/v1/demand/settings", map[string]any{"return_phase": ""}, http.StatusForbidden)

	// Chi non ha un ruolo sul progetto non lo riporta; senza motivazione non si può.
	body := map[string]any{"reason": "Il fornitore non può consegnare entro giugno", "constraints": "Fermo normativo di fine anno",
		"alternatives": []map[string]any{{"text": "Consegna in due rilasci", "cost_cents": 500_000, "days": 30}, {"text": "Solo il micro-bonifico"}}}
	e.team.do("POST", "/api/v1/projects/"+prjKey+"/return", body, http.StatusForbidden)
	if c := codiceErrore(e.admin.doRaw("POST", "/api/v1/projects/"+prjKey+"/return", map[string]any{"reason": "  "})); c != "validation.required" {
		t.Fatalf("motivazione: %q", c)
	}
	ret := e.admin.do("POST", "/api/v1/projects/"+prjKey+"/return", body, http.StatusCreated)
	if ret["status"] != "open" || ret["from_phase"] != "In esecuzione" || ret["to_phase"] != "Da ridecidere" || len(ret["alternatives"].([]any)) != 2 {
		t.Fatalf("ritorno: %v", ret)
	}
	if got := e.statoDi(reqKey); got != "Da ridecidere" {
		t.Fatalf("la richiesta deve tornare al business: %q", got)
	}
	// Una richiesta può tornare una volta sola finché non si decide.
	if c := codiceErrore(e.admin.doRaw("POST", "/api/v1/projects/"+prjKey+"/return", body)); c != "validation.ritorno.already_open" {
		t.Fatalf("doppio ritorno: %q", c)
	}
	// Il progetto resta dov'è e dice che aspetta il business.
	ps := e.admin.do("GET", "/api/v1/projects/"+prjKey+"/return", nil, http.StatusOK)
	if ps["waiting"] == nil || ps["can_return"] != true || ps["project_open"] != true || ps["configured"] != true {
		t.Fatalf("stato nel progetto: %v", ps)
	}

	// Nel portale lo sponsor vede esito, motivazione e alternative e può decidere; chi è estraneo no.
	v := e.sponsor.do("GET", "/api/v1/portal/requests/"+reqKey+"/return", nil, http.StatusOK)
	r := v["return"].(map[string]any)
	if v["can_decide"] != true || r["reason"] != body["reason"] || r["constraints"] != "Fermo normativo di fine anno" || r["outcome"] != "not_feasible" {
		t.Fatalf("il business vede: %v", v)
	}
	e.team.do("POST", "/api/v1/portal/requests/"+reqKey+"/return/decide", map[string]any{"decision": "proceed", "alternative": 0}, http.StatusForbidden)
	if c := codiceErrore(e.sponsor.doRaw("POST", "/api/v1/portal/requests/"+reqKey+"/return/decide", map[string]any{"decision": "proceed"})); c != "validation.required" {
		t.Fatalf("serve l'alternativa: %q", c)
	}
	// Strada 1: prosegue con un'alternativa, la richiesta torna in esecuzione.
	d := e.sponsor.do("POST", "/api/v1/portal/requests/"+reqKey+"/return/decide", map[string]any{"decision": "proceed", "alternative": 0, "note": "Va bene in due rilasci"}, http.StatusOK)
	dr := d["return"].(map[string]any)
	if dr["status"] != "proceed" || num(dr["chosen_alternative"]) != 0 || dr["decided_by"] != "sponsor" || dr["decision_note"] != "Va bene in due rilasci" {
		t.Fatalf("decisione: %v", dr)
	}
	if got := e.statoDi(reqKey); got != "In esecuzione" {
		t.Fatalf("dopo «prosegui»: %q", got)
	}
	e.sponsor.do("POST", "/api/v1/portal/requests/"+reqKey+"/return/decide", map[string]any{"decision": "close", "note": "x"}, http.StatusUnprocessableEntity)
	if ps = e.admin.do("GET", "/api/v1/projects/"+prjKey+"/return", nil, http.StatusOK); ps["waiting"] != nil || len(ps["history"].([]any)) != 1 {
		t.Fatalf("storia nel progetto: %v", ps)
	}

	// Strada 3: stesso progetto, il business chiude. Il budget non impegnato (30.000 - 10.000 speso) torna a Sviluppo.
	e.admin.do("POST", "/api/v1/projects/"+prjKey+"/return", map[string]any{"reason": "Ancora non fattibile", "alternatives": []map[string]any{}}, http.StatusCreated)
	if c := codiceErrore(e.sponsor.doRaw("POST", "/api/v1/portal/requests/"+reqKey+"/return/decide", map[string]any{"decision": "close"})); c != "validation.required" {
		t.Fatalf("la chiusura vuole la motivazione: %q", c)
	}
	// Con un ritorno aperto la chiusura diretta spetta al business (non al PM).
	if c := codiceErrore(e.pm.doRaw("POST", "/api/v1/projects/"+prjKey+"/close-return", map[string]any{"reason": "x"})); c == "" {
		t.Fatal("il PM non chiude al posto del business")
	}
	if c := codiceErrore(e.fin.doRaw("POST", "/api/v1/projects/"+prjKey+"/close-return", map[string]any{"reason": "x"})); c != "validation.ritorno.decision_pending" {
		t.Fatalf("decisione pendente: %q", c)
	}
	before := e.tree(e.fin, period)
	if i64(before["Progetto Portale clienti"]["allocated_cents"]) != 3_000_000 {
		t.Fatalf("prima: %v", before["Progetto Portale clienti"])
	}
	cl := e.sponsor.do("POST", "/api/v1/portal/requests/"+reqKey+"/return/decide", map[string]any{"decision": "close", "note": "Non lo facciamo più quest'anno"}, http.StatusOK)
	if cl["return"].(map[string]any)["status"] != "closed" || cl["closed"].(map[string]any)["budget"] != nil {
		t.Fatalf("chiusura: %v", cl)
	}
	if got := e.statoDi(reqKey); got != "Respinta" {
		t.Fatalf("la richiesta si chiude: %q", got)
	}
	if got := e.statoDi(prjKey); got != "Annullato" {
		t.Fatalf("il progetto si annulla: %q", got)
	}
	after := e.tree(e.fin, period)
	if i64(after["Progetto Portale clienti"]["allocated_cents"]) != 1_000_000 || i64(after["Sviluppo"]["reserve_cents"]) != i64(before["Sviluppo"]["reserve_cents"])+2_000_000 {
		t.Fatalf("dopo: progetto %v, Sviluppo %v (prima %v)", after["Progetto Portale clienti"], after["Sviluppo"], before["Sviluppo"])
	}
	// Il movimento «return» è tracciato, nello stesso batch, con la motivazione; la restituzione la vede solo chi ha il permesso.
	var kind, reason string
	var amount int64
	if err := e.d.Owner.QueryRow(context.Background(), `select kind, amount_cents, reason from budget_movements where tenant_id = $1 and allocation_id = $2 and kind = 'return'`,
		e.tenantID, alloc).Scan(&kind, &amount, &reason); err != nil {
		t.Fatal(err)
	}
	if amount != -2_000_000 || reason != "Non lo facciamo più quest'anno" {
		t.Fatalf("movimento: %d %q", amount, reason)
	}
	fin := e.fin.do("GET", "/api/v1/projects/"+prjKey+"/return", nil, http.StatusOK)
	br := fin["budget_returns"].([]any)
	if len(br) != 1 || i64(br[0].(map[string]any)["total_cents"]) != 2_000_000 {
		t.Fatalf("restituzioni: %v", fin["budget_returns"])
	}
	if sp := e.sponsor.do("GET", "/api/v1/projects/"+prjKey+"/return", nil, http.StatusOK); len(sp["budget_returns"].([]any)) != 0 {
		t.Fatalf("lo sponsor non vede la finanza: %v", sp["budget_returns"])
	}
	e.admin.do("POST", "/api/v1/projects/"+prjKey+"/close-return", map[string]any{"reason": "ancora"}, http.StatusUnprocessableEntity)
	_ = reqID
}

func TestRitornoVariazioneERichiesta(t *testing.T) {
	e := newBudgetEnv(t, "ritv")
	period, ids := e.baseTree()
	reqKey, reqID, prjKey, _, _ := e.ritornoCoppia("Portale fornitori", period, ids["dev"])
	if _, err := e.d.Owner.Exec(context.Background(), `update ext_demand set estimate_high_cents = 8000000 where tenant_id = $1 and element_id = $2`, e.tenantID, reqID); err != nil {
		t.Fatal(err)
	}
	e.admin.do("POST", "/api/v1/projects/"+prjKey+"/return", map[string]any{"reason": "Serve più tempo e più budget",
		"alternatives": []map[string]any{{"text": "Allargare il perimetro"}}}, http.StatusCreated)
	// Strada 2: variazione. Senza importi non si può; con importi la richiesta torna in Approvazione con la stima aggiornata.
	url := "/api/v1/portal/requests/" + reqKey + "/return/decide"
	if c := codiceErrore(e.sponsor.doRaw("POST", url, map[string]any{"decision": "variation"})); c != "validation.required" {
		t.Fatalf("variazione vuota: %q", c)
	}
	d := e.sponsor.do("POST", url, map[string]any{"decision": "variation", "extra_budget_cents": 1_500_000, "extra_days": 20, "note": "Per il collaudo"}, http.StatusOK)
	v := d["return"].(map[string]any)["variation"].(map[string]any)
	if d["return"].(map[string]any)["status"] != "variation" || i64(v["extra_budget_cents"]) != 1_500_000 || i64(v["estimate_before_cents"]) != 8_000_000 {
		t.Fatalf("variazione: %v", d)
	}
	if got := e.statoDi(reqKey); got != "Approvazione" {
		t.Fatalf("la variazione torna in Approvazione: %q", got)
	}
	var high int64
	if err := e.d.Owner.QueryRow(context.Background(), `select estimate_high_cents from ext_demand where tenant_id = $1 and element_id = $2`, e.tenantID, reqID).Scan(&high); err != nil || high != 9_500_000 {
		t.Fatalf("stima: %d %v", high, err)
	}
}

func TestChiudiERestituisciDirettamente(t *testing.T) {
	e := newBudgetEnv(t, "ritc")
	period, ids := e.baseTree()
	_, _, prjKey, prjID, alloc := e.ritornoCoppia("Portale agenti", period, ids["dev"])
	e.speso(prjID, 800_000)
	// Un budget di progetto collegato al nodo: dopo la chiusura non impegna più il nodo ristretto.
	bud := e.fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": prjKey, "fiscal_year_id": e.fy, "allocation_id": alloc,
		"lines": []map[string]any{{"cost_category_id": e.categories()["CONS"], "amount_cents": 2_500_000}}}, http.StatusCreated)

	e.team.do("GET", "/api/v1/projects/"+prjKey+"/close-preview", nil, http.StatusForbidden)
	pv := e.admin.do("GET", "/api/v1/projects/"+prjKey+"/close-preview", nil, http.StatusOK)
	b := pv["budget"].(map[string]any)
	tg := b["by_target"].([]any)
	if i64(b["total_cents"]) != 2_200_000 || len(tg) != 1 || tg[0].(map[string]any)["parent_label"] != "Sviluppo" || i64(tg[0].(map[string]any)["cents"]) != 2_200_000 {
		t.Fatalf("anteprima: %v", b)
	}
	// L'anteprima non scrive niente.
	if n := e.tree(e.fin, period)["Progetto Portale agenti"]; i64(n["allocated_cents"]) != 3_000_000 {
		t.Fatalf("l'anteprima ha scritto: %v", n)
	}
	if c := codiceErrore(e.admin.doRaw("POST", "/api/v1/projects/"+prjKey+"/close-return", map[string]any{"reason": ""})); c != "validation.required" {
		t.Fatalf("motivazione: %q", c)
	}
	e.team.do("POST", "/api/v1/projects/"+prjKey+"/close-return", map[string]any{"reason": "x"}, http.StatusForbidden)
	res := e.admin.do("POST", "/api/v1/projects/"+prjKey+"/close-return", map[string]any{"reason": "Priorità cambiate"}, http.StatusOK)
	if i64(res["budget"].(map[string]any)["total_cents"]) != 2_200_000 || res["project_phase"] != "Annullato" {
		t.Fatalf("chiusura: %v", res)
	}
	if n := e.tree(e.fin, period)["Progetto Portale agenti"]; i64(n["allocated_cents"]) != 800_000 {
		t.Fatalf("dopo: %v", n)
	}
	var linked *string
	var declined bool
	if err := e.d.Owner.QueryRow(context.Background(), `select allocation_id::text, allocation_declined from budgets where id::text = $1`, bud["id"]).Scan(&linked, &declined); err != nil || linked != nil || !declined {
		t.Fatalf("il budget si scollega: %v %v %v", linked, declined, err)
	}
	// Un secondo tentativo dice che è già chiuso.
	if c := codiceErrore(e.admin.doRaw("POST", "/api/v1/projects/"+prjKey+"/close-return", map[string]any{"reason": "di nuovo"})); c != "validation.ritorno.project_closed" {
		t.Fatalf("doppia chiusura: %q", c)
	}
}
