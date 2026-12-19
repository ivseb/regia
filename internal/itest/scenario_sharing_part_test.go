//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Un progetto del reparto Pagamenti affida una parte (l'epic del work package) al team Liquidazioni del reparto
// Sinistri con livello «collaborate»: il team lavora sulla parte e sulle sue story, vede le dipendenze che la
// toccano verso ciò che può leggere, ma non vede i costi del progetto, né il progetto, né le altre parti.
func TestScenarioPartSharedWithTeam(t *testing.T) {
	e := newTracEnv(t)
	dept := func(name string) string {
		return e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "department"}, http.StatusCreated)["id"].(string)
	}
	payments, claims := dept("Reparto pagamenti"), dept("Reparto sinistri")
	core, _ := teamStory(t, e, "Core", payments, "Lavoro del team")
	liq, liqStory := teamStory(t, e, "Liquidazioni", claims, "Perizia online")
	worker := unitMember(t, e, "piera")
	if _, err := testDB.Owner.Exec(context.Background(), `insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)`, e.tenantID, teamOf(t, e, liq), worker.member); err != nil {
		t.Fatal(err)
	}

	prj := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Pagamenti istantanei", "template": "agile", "no_phases": true}, http.StatusCreated)
	pk := prj["key"].(string)
	part := func(title string) (wp map[string]any, epic string) {
		wp = e.admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": title, "delivery_mode": "agile",
			"team_id": teamOf(t, e, core), "start": "2031-03-03", "end": "2031-03-28"}, http.StatusCreated)
		return wp, e.admin.do("POST", "/api/v1/plan-items/"+wp["id"].(string)+"/epic", nil, http.StatusOK)["key"].(string)
	}
	wpShared, epicShared := part("Rimborsi veloci")
	wpOther, epicOther := part("Conti correnti")
	story := func(title, parent string) string {
		return e.admin.do("POST", "/api/v1/work/spaces/"+core+"/items", map[string]any{"type": "story", "title": title, "parent": parent}, http.StatusCreated)["key"].(string)
	}
	inPart, inOther := story("Calcolo del rimborso", epicShared), story("Apertura del conto", epicOther)
	link := func(from, to string) {
		e.admin.do("POST", "/api/v1/elements/"+from+"/links", map[string]any{"type": "blocks", "direction": "out", "target": to}, http.StatusCreated)
	}
	link(inOther, inPart)  // una story dell'altra parte blocca quella condivisa: Liquidazioni non la legge
	link(inPart, liqStory) // la story condivisa blocca il lavoro del team: Liquidazioni la legge

	worker.do("GET", "/api/v1/elements/"+epicShared, nil, http.StatusNotFound)
	e.admin.do("PUT", "/api/v1/elements/"+epicShared+"/shares/"+claims, map[string]any{"level": "collaborate", "reason": "Liquidazioni calcola i rimborsi"}, http.StatusNoContent)

	// Lavora sulla parte: la legge, modifica la sua story e l'epic.
	worker.do("GET", "/api/v1/elements/"+epicShared, nil, http.StatusOK)
	el := worker.do("GET", "/api/v1/elements/"+inPart, nil, http.StatusOK)["element"].(map[string]any)
	worker.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": "Calcolo del rimborso v2"}, http.StatusOK)
	epic := worker.do("GET", "/api/v1/elements/"+epicShared, nil, http.StatusOK)["element"].(map[string]any)
	worker.do("PATCH", "/api/v1/elements/"+epic["id"].(string), map[string]any{"version": epic["version"], "title": "Rimborsi veloci (Liquidazioni)"}, http.StatusOK)

	// Dipendenze: vede quella verso il proprio lavoro, non la story dell'altra parte che blocca la sua.
	links := worker.do("GET", "/api/v1/elements/"+inPart+"/links", nil, http.StatusOK)
	var visible []string
	for _, r := range cList(links["relations"]) {
		visible = append(visible, cObj(r)["key"].(string))
	}
	if len(visible) != 1 || visible[0] != liqStory {
		t.Fatalf("dipendenze visibili al team: %v", visible)
	}
	if hidden, _ := links["hidden"].(float64); hidden != 1 {
		t.Fatalf("la dipendenza non leggibile deve risultare nascosta: %v", links["hidden"])
	}
	if body := jsonString(links); strings.Contains(body, inOther) || strings.Contains(body, "Apertura del conto") {
		t.Fatalf("la dipendenza nascosta lascia trapelare la story dell'altra parte: %s", body)
	}

	// Le altre parti restano chiuse, nella scheda, nelle ricerche e nelle dipendenze.
	for _, k := range []string{epicOther, inOther} {
		worker.do("GET", "/api/v1/elements/"+k, nil, http.StatusNotFound)
	}
	for _, q := range []string{"conto", "Conti correnti"} {
		if found := worker.doRaw("GET", "/api/v1/elements?q="+strings.ReplaceAll(q, " ", "%20"), nil).body; strings.Contains(found, inOther) || strings.Contains(found, epicOther) {
			t.Fatalf("la ricerca mostra un'altra parte: %s", found)
		}
	}
	if found := worker.doRaw("GET", "/api/v1/elements?q=rimborso", nil).body; !strings.Contains(found, inPart) {
		t.Fatalf("la ricerca non mostra la parte affidata: %s", found)
	}
	other := worker.do("GET", "/api/v1/elements/"+epicShared, nil, http.StatusOK)["element"].(map[string]any)
	worker.do("PATCH", "/api/v1/elements/"+e.admin.do("GET", "/api/v1/elements/"+inOther, nil, http.StatusOK)["element"].(map[string]any)["id"].(string),
		map[string]any{"version": other["version"], "title": "Intrusione"}, http.StatusNotFound)

	// Costi e conti: nessun accesso alla finanza né al progetto e alle sue parti.
	for _, p := range []string{"/api/v1/finance/overview", "/api/v1/finance/costs", "/api/v1/finance/budgets", "/api/v1/finance/projects", "/api/v1/finance/work-logs"} {
		worker.do("GET", p, nil, http.StatusForbidden)
	}
	worker.do("POST", "/api/v1/finance/costs", map[string]any{"amount_cents": 100}, http.StatusForbidden)
	for _, p := range []string{"/api/v1/projects/" + pk + "/plan", "/api/v1/projects/" + pk + "/overview", "/api/v1/projects/" + pk + "/parts",
		"/api/v1/projects/" + pk + "/tranches", "/api/v1/plan-items/" + wpShared["id"].(string), "/api/v1/plan-items/" + wpShared["id"].(string) + "/part",
		"/api/v1/plan-items/" + wpShared["id"].(string) + "/part/board", "/api/v1/plan-items/" + wpOther["id"].(string) + "/part"} {
		worker.do("GET", p, nil, http.StatusNotFound)
	}
	if listed := worker.doRaw("GET", "/api/v1/projects", nil).body; strings.Contains(listed, pk) {
		t.Fatalf("l'elenco dei progetti mostra il progetto di un altro reparto: %s", listed)
	}
}
