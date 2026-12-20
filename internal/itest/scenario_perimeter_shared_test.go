//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// S8: una richiesta di Pagamenti condivisa con il reparto Sinistri si conta una volta sola nei totali
// (sotto l'unità responsabile, non sotto quella con cui è condivisa), e una firma in attesa di una
// persona dell'altro reparto compare comunque nel suo «Da fare».
func TestScenarioSharedItemCountsOnceAndSignerSeesTodo(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	direction := spUnit(t, e, "Direzione operazioni", "division", "", "")
	payments, claims := spUnit(t, e, "Reparto pagamenti", "department", direction, ""), spUnit(t, e, "Reparto sinistri", "department", direction, "")
	signer := unitMember(t, e, "firmataria")
	e.admin.do("PUT", "/api/v1/org/units/"+claims+"/members/"+signer.member, map[string]any{"role": "member"}, http.StatusOK)

	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Pagamenti istantanei", "sponsor_id": e.admin.member}, http.StatusCreated)
	id, key := req["id"].(string), req["key"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+id+"/unit", map[string]any{"unit_id": payments, "reason": "Richiesta del reparto"}, http.StatusNoContent)
	e.admin.do("PUT", "/api/v1/elements/"+id+"/shares/"+claims, map[string]any{"level": "read", "reason": "Interessa anche i sinistri"}, http.StatusNoContent)

	// Il perimetro in testata conta gli elementi per unità responsabile: la richiesta sta sotto Pagamenti
	// (e sotto la direzione che la contiene), non sotto Sinistri con cui è solo condivisa.
	total := func(unit string) int {
		return len(cList(e.admin.do("GET", "/api/v1/elements?q=type:business_request&scope_id="+unit, nil, http.StatusOK)["items"]))
	}
	if got := total(""); got != 1 {
		t.Fatalf("totale dell'organizzazione: %v, atteso 1", got)
	}
	if byPayments, byClaims := total(payments), total(claims); byPayments != 1 || byClaims != 0 {
		t.Fatalf("la richiesta condivisa si conta sotto l'unità responsabile e non sotto l'altra: Pagamenti %v, Sinistri %v", byPayments, byClaims)
	}
	if got := total(direction); got != 1 {
		t.Fatalf("la direzione conta la richiesta condivisa %v volte, attesa 1", got)
	}

	var approval string
	if err := testDB.Owner.QueryRow(ctx, `insert into approval_requests (tenant_id, element_id, stage, subject, status, requested_by)
		values ($1, $2, 'Prova', 'phase_gate', 'pending', $3) returning id::text`, e.tenantID, id, e.admin.member).Scan(&approval); err != nil {
		t.Fatal(err)
	}
	spExec(t, `insert into approval_steps (tenant_id, request_id, ordinal, approver_member_id, decision) values ($1, $2, 1, $3, 'pending')`, e.tenantID, approval, signer.member)
	spExec(t, `select approval_refresh_assignees($1, $2)`, approval, e.tenantID)
	if body := signer.doRaw("GET", "/api/v1/todo", nil).body; !strings.Contains(body, key) {
		t.Fatalf("la firma in attesa non compare nel «Da fare» della persona dell'altro reparto: %s", body)
	}
	if n := signer.do("GET", "/api/v1/todo/count", nil, http.StatusOK)["decisions"]; n != float64(1) {
		t.Fatalf("decisioni da prendere nel conteggio: %v, attesa 1", n)
	}
}

// S9: il direttore (responsabile dell'unità Direzione IT, nessun altro ruolo) vede in aggregato il lavoro
// di tutte le unità sotto la direzione: ricerca, perimetro in testata, conteggi dei team e cruscotto.
func TestScenarioDirectorSeesAggregateOfSubtree(t *testing.T) {
	e := newTracEnv(t)
	director, outsider := unitMember(t, e, "direttore"), unitMember(t, e, "estraneo")
	direction := spUnit(t, e, "Direzione IT", "division", "", director.member)
	payments, claims := spUnit(t, e, "Reparto pagamenti", "department", direction, ""), spUnit(t, e, "Reparto sinistri", "department", direction, "")
	other := spUnit(t, e, "Reparto marketing", "department", "", "")
	paySpace, payKey := teamStory(t, e, "Core", payments, "Bonifico istantaneo")
	claimSpace, claimKey := teamStory(t, e, "Liquidazioni", claims, "Perizia online")
	_, otherKey := teamStory(t, e, "Campagne", other, "Newsletter")
	e.admin.do("PUT", "/api/v1/org/units/"+direction+"/members/"+director.member, map[string]any{"role": "manager"}, http.StatusOK)

	found := director.doRaw("GET", "/api/v1/elements?q=type:story&scope_id="+direction, nil).body
	if !strings.Contains(found, payKey) || !strings.Contains(found, claimKey) || strings.Contains(found, otherKey) {
		t.Fatalf("la ricerca del direttore nel perimetro della direzione: %s", found)
	}
	for _, space := range []string{paySpace, claimSpace} {
		if got := spOpen(t, director, space); got != 1 {
			t.Fatalf("il direttore conta %v story aperte nello spazio %s, attesa 1", got, space)
		}
	}
	var names []string
	for _, u := range cList(director.do("GET", "/api/v1/org/programs", nil, http.StatusOK)["units"]) {
		names = append(names, cObj(u)["name"].(string))
	}
	if !strings.Contains(strings.Join(names, ","), "Direzione IT") {
		t.Fatalf("il direttore non trova la sua direzione tra i perimetri: %v", names)
	}
	// Chi non guida la direzione non vede nulla di tutto questo.
	outsider.do("GET", "/api/v1/elements/"+payKey, nil, http.StatusNotFound)
	// Il cruscotto di portafoglio aggrega le richieste di tutte le unità della direzione.
	req := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Pagamenti istantanei", "sponsor_id": e.admin.member}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+req+"/unit", map[string]any{"unit_id": payments, "reason": "Richiesta del reparto"}, http.StatusNoContent)
	// Conta anche una richiesta che il direttore legge (ne è sponsor) e che un reparto della direzione ha
	// chiesto, senza unità responsabile; una che legge ma viene da fuori non è del suo portafoglio.
	for unit, title := range map[string]string{claims: "Perizie con foto", other: "Campagna estiva"} {
		id := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "sponsor_id": director.member}, http.StatusCreated)["id"].(string)
		if _, err := testDB.Owner.Exec(context.Background(), `update ext_demand set requesting_unit_id = $2 where element_id = $1`, id, unit); err != nil {
			t.Fatal(err)
		}
		director.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)
	}
	raw := director.doRaw("GET", "/api/v1/dashboard/portfolio", nil)
	if raw.status != http.StatusOK {
		t.Fatalf("cruscotto del direttore: %d %s", raw.status, raw.body)
	}
	var dash map[string]any
	if err := json.Unmarshal([]byte(raw.body), &dash); err != nil {
		t.Fatal(err)
	}
	if got := cObj(dash["total"])["count"]; got != float64(2) {
		t.Fatalf("il cruscotto del direttore conta %v richieste della direzione, attese 2", got)
	}
	// Il resto della pagina del cruscotto si apre senza errori: i pannelli sono suoi, gli indicatori
	// dell'organizzazione non li riceve.
	director.do("GET", "/api/v1/dashboard/portfolio/layout", nil, http.StatusOK)
	if sum := director.do("GET", "/api/v1/indicators/summary", nil, http.StatusOK); sum["total"] != float64(0) {
		t.Fatalf("riepilogo degli indicatori per il direttore: %v", sum)
	}
	// Le altre viste personali e di pianificazione mostrano il suo perimetro invece di rifiutarlo; la
	// graduatoria, che confronta tutto il portafoglio con il plafond, resta a chi legge tutta l'organizzazione.
	for _, path := range []string{"/api/v1/devsecops/cab/inbox", "/api/v1/portfolio/checkpoints", "/api/v1/work/timesheet", "/api/v1/projects/portfolio"} {
		director.do("GET", path, nil, http.StatusOK)
	}
	if items := cList(director.do("GET", "/api/v1/demand/roadmap", nil, http.StatusOK)["items"]); len(items) == 0 {
		t.Fatal("la roadmap del direttore non mostra le richieste della sua direzione")
	}
	director.do("GET", "/api/v1/portfolio/control-room", nil, http.StatusForbidden)
	// Chi amministra lo vede come lo vede il direttore anche simulandolo in sola lettura, dove la transazione
	// non può creare tabelle. Il filtro vuoto cambia la chiave della cache: la risposta va ricalcolata.
	e.admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": director.member, "read_only": true}, http.StatusNoContent)
	seen := e.admin.do("GET", "/api/v1/dashboard/portfolio?driver=", nil, http.StatusOK)
	e.admin.do("DELETE", "/api/v1/admin/impersonation", nil, http.StatusNoContent)
	if got := cObj(seen["total"])["count"]; got != float64(2) {
		t.Fatalf("il cruscotto simulato conta %v richieste, attese 2", got)
	}
}
