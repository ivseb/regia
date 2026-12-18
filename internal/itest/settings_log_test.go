//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
)

// Registro delle modifiche di configurazione (docs/sviluppo/registro-config.md): le ultime
// modifiche di un oggetto le legge chi può configurarlo (e solo quelle del suo oggetto), il
// filtro per area del registro intero, ordine e limite.

// actionsOf: le azioni degli eventi di una risposta, nell'ordine in cui arrivano.
func actionsOf(resp map[string]any) []string {
	var out []string
	for _, it := range asList(resp["items"]) {
		out = append(out, asObj(it)["action"].(string))
	}
	return out
}

func TestRegistroConfigUltimeModifiche(t *testing.T) {
	e := newRespEnv(t, viewers("uno", "nessuno"))
	adm := e.adm
	proc := adm.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)
	adm.do("POST", "/api/v1/processes", map[string]any{"key": "altro_processo", "name": "Altro processo", "type": proc["type"], "copy_from": "demand_standard"}, http.StatusCreated)
	uno, nessuno := e.as("uno"), e.as("nessuno")
	e.assign("processes", "process", "demand_standard", map[string]any{"member_id": e.ids["uno"]})

	// Tre modifiche a demand_standard (due dell'amministratore, una del responsabile) e una all'altro processo.
	adm.do("PATCH", "/api/v1/processes/demand_standard", map[string]any{"description": "prima"}, http.StatusOK)
	adm.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "altrove"}, http.StatusOK)
	uno.do("PATCH", "/api/v1/processes/demand_standard", map[string]any{"description": "seconda"}, http.StatusOK)
	adm.do("PATCH", "/api/v1/processes/demand_standard", map[string]any{"description": "terza"}, http.StatusOK)

	// Il responsabile dell'oggetto legge le sue ultime modifiche, con chi e payload.
	q := "/api/v1/config-audit?area=processes&kind=process&key="
	mine := uno.do("GET", q+"demand_standard", nil, http.StatusOK)
	// Le tre modifiche e, sotto, quelle di quando il processo è stato preparato.
	if got := actionsOf(mine); len(got) != 5 || strings.Join(got[:3], ",") != "process.update,process.update,process.update" {
		t.Fatalf("modifiche del processo del responsabile: %v", got)
	}
	items := asList(mine["items"])
	first, second := asObj(items[0]), asObj(items[1])
	if first["seq"].(float64) <= second["seq"].(float64) {
		t.Fatalf("dalla più recente: %v e %v", first["seq"], second["seq"])
	}
	if second["actor_name"] != "uno" || first["actor_name"] == nil || first["area"] != "processes" {
		t.Fatalf("chi e area dell'evento: %v %v", first, second)
	}
	if asObj(first["payload"]) == nil || asObj(first["payload"])["input"] == nil {
		t.Fatalf("il payload deve arrivare (serve a «Ripristina questi valori»): %v", first["payload"])
	}
	if mine["can_audit"] != false {
		t.Fatalf("il responsabile non ha audit.read: %v", mine["can_audit"])
	}
	// Tutti gli eventi sono di quel processo.
	id := proc["id"]
	for _, it := range items {
		if asObj(it)["entity_id"] != id {
			t.Fatalf("evento di un altro oggetto: %v", it)
		}
	}

	// Il limite: uno solo, il più recente; fuori misura è un errore.
	one := uno.do("GET", q+"demand_standard&limit=1", nil, http.StatusOK)
	if len(asList(one["items"])) != 1 || asObj(asList(one["items"])[0])["seq"] != first["seq"] {
		t.Fatalf("limit=1: %v", one["items"])
	}
	uno.do("GET", q+"demand_standard&limit=0", nil, http.StatusBadRequest)
	uno.do("GET", q+"demand_standard&limit=51", nil, http.StatusBadRequest)

	// Un altro oggetto, l'area intera, un'altra area, chi non configura niente: 403.
	uno.do("GET", q+"altro_processo", nil, http.StatusForbidden)
	uno.do("GET", "/api/v1/config-audit?area=processes", nil, http.StatusForbidden)
	uno.do("GET", "/api/v1/config-audit?area=reviews", nil, http.StatusForbidden)
	uno.do("GET", "/api/v1/config-audit?area=risks", nil, http.StatusForbidden)
	nessuno.do("GET", q+"demand_standard", nil, http.StatusForbidden)
	// Dati sbagliati.
	adm.do("GET", "/api/v1/config-audit?area=boh", nil, http.StatusBadRequest)
	adm.do("GET", "/api/v1/config-audit?area=processes&kind=review_type&key=x", nil, http.StatusBadRequest)

	// L'amministratore: area intera (tutte e quattro le modifiche più la creazione), oggetto, e can_audit.
	all := adm.do("GET", "/api/v1/config-audit?area=processes&limit=50", nil, http.StatusOK)
	if got := actionsOf(all); len(got) < 5 || all["can_audit"] != true {
		t.Fatalf("area intera: %v can_audit=%v", got, all["can_audit"])
	}
	for _, a := range actionsOf(all) {
		if !strings.HasPrefix(a, "process.") && !strings.HasPrefix(a, "coinvolgi") && !strings.HasPrefix(a, "avvio.process") {
			t.Fatalf("azione fuori area: %s", a)
		}
	}
	def := adm.do("GET", q+"demand_standard&limit=50", nil, http.StatusOK)
	if got := actionsOf(def); len(got) < 5 || strings.Join(got[:3], ",") != "process.update,process.update,process.update" {
		t.Fatalf("l'oggetto vede le sue modifiche: %v", got)
	}
	for _, it := range asList(def["items"]) {
		if asObj(it)["entity_id"] != id {
			t.Fatalf("evento di un altro oggetto: %v", it)
		}
	}
	altro := adm.do("GET", q+"altro_processo&limit=50", nil, http.StatusOK)
	for _, it := range asList(altro["items"]) {
		if asObj(it)["entity_id"] == id {
			t.Fatalf("modifica di un altro processo: %v", it)
		}
	}
	if len(asList(altro["items"])) < 2 {
		t.Fatalf("altro processo: creato e modificato: %v", actionsOf(altro))
	}

	// Un'area fuori da config_owners: serve il permesso dell'area.
	uno.do("GET", "/api/v1/config-audit?area=finance", nil, http.StatusForbidden)
	adm.do("GET", "/api/v1/config-audit?area=finance", nil, http.StatusOK)
}

func TestRegistroConfigFiltroArea(t *testing.T) {
	e := newRespEnv(t, viewers("uno"))
	adm := e.adm
	proc := adm.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)
	adm.do("PATCH", "/api/v1/processes/demand_standard", map[string]any{"description": "per l'area"}, http.StatusOK)
	e.assign("processes", "process", "demand_standard", map[string]any{"member_id": e.ids["uno"]})
	_ = proc

	byArea := func(area string) []string {
		return actionsOf(adm.do("GET", "/api/v1/audit?limit=200&area="+area, nil, http.StatusOK))
	}
	proc2 := byArea("processes")
	if len(proc2) == 0 {
		t.Fatal("area processi vuota")
	}
	for _, a := range proc2 {
		if !strings.HasPrefix(a, "process.") && !strings.HasPrefix(a, "coinvolgi") && !strings.HasPrefix(a, "avvio.process") {
			t.Fatalf("area processi: azione estranea %s", a)
		}
	}
	people := byArea("people")
	found := false
	for _, a := range people {
		if a == "config_owner.assign" {
			found = true
		}
		if strings.HasPrefix(a, "process.") {
			t.Fatalf("area persone: azione estranea %s", a)
		}
	}
	if !found {
		t.Fatalf("area persone: manca config_owner.assign: %v", people)
	}
	// Combinato con un altro filtro e senza area: nessuna regressione.
	if got := actionsOf(adm.do("GET", "/api/v1/audit?area=processes&action=process.update", nil, http.StatusOK)); len(got) != 1 {
		t.Fatalf("area e azione: %v", got)
	}
	if got := actionsOf(adm.do("GET", "/api/v1/audit?limit=200", nil, http.StatusOK)); len(got) <= len(proc2) {
		t.Fatalf("senza area ci sono più eventi: %d contro %d", len(got), len(proc2))
	}
	adm.do("GET", "/api/v1/audit?area=boh", nil, http.StatusBadRequest)
	// Il registro intero resta riservato.
	e.as("uno").do("GET", "/api/v1/audit?area=processes", nil, http.StatusForbidden)
}
