package itest

import (
	"net/http"
	"strings"
	"testing"
)

// «Proponi al comitato» (verifica di usabilità, C33, C37, C39). Chi segue la richiesta la propone a un organo
// con la domanda da decidere; il segretario la trova nel «Da fare» e la aggiunge alla prossima seduta; il punto
// porta la domanda e la descrizione breve; a seduta convocata i membri sono avvisati e il conteggio è scritto.
func TestPropostaAlComitato(t *testing.T) {
	c := newComitatiEnv(t, "prop")
	r := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Archivio documentale", "description": "Sostituire l'archivio dei contratti.",
		"sponsor_id": c.spo.member, "estimate_low_cents": 8_000_000, "estimate_high_cents": 10_000_000}, http.StatusCreated)
	id, key := r["id"].(string), r["key"].(string)
	view := "/api/v1/governance/requests/" + key + "/proposals"

	// Nessuna seduta in programma: nessun organo tra cui scegliere, e proporre dà un errore comprensibile.
	v := c.dm.do("GET", view, nil, http.StatusOK)
	if v["can_propose"] != true || len(c.list(v["bodies"])) != 0 {
		t.Fatalf("senza sedute: %v", v)
	}
	c.dm.do("POST", view, map[string]any{"body_id": c.bodyID, "ask": "Approvare il budget."}, http.StatusUnprocessableEntity)

	mt := c.seg.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": c.bodyID, "scheduled_at": "2037-03-01T10:00:00Z"}, http.StatusCreated)
	mid := mt["id"].(string)
	v = c.dm.do("GET", view, nil, http.StatusOK)
	bodies := c.list(v["bodies"])
	if len(bodies) != 1 || c.obj(bodies[0])["name"] != "Comitato investimenti" || c.obj(bodies[0])["decider"] != "segretario" || c.obj(bodies[0])["next_meeting_id"] != mid {
		t.Fatalf("organi con sedute in programma: %v", v["bodies"])
	}
	// Chi non segue la richiesta non può proporla.
	if got := c.mem.do("GET", view, nil, http.StatusOK); got["can_propose"] == true {
		t.Fatalf("un membro non propone: %v", got)
	}
	c.mem.do("POST", view, map[string]any{"body_id": c.bodyID, "ask": "Provo."}, http.StatusForbidden)
	// Serve il testo della domanda.
	c.dm.do("POST", view, map[string]any{"body_id": c.bodyID, "ask": "  "}, http.StatusUnprocessableEntity)

	c.dm.do("POST", view, map[string]any{"body_id": c.bodyID, "ask": "Approvare il budget di 100.000 euro."}, http.StatusCreated)
	c.dm.do("POST", view, map[string]any{"body_id": c.bodyID, "ask": "Di nuovo."}, http.StatusUnprocessableEntity) // già in attesa
	v = c.dm.do("GET", view, nil, http.StatusOK)
	props := c.list(v["proposals"])
	if len(props) != 1 || c.obj(props[0])["status"] != "open" || c.obj(props[0])["body"] != "Comitato investimenti" {
		t.Fatalf("proposta fatta: %v", v["proposals"])
	}
	pid := c.obj(props[0])["id"].(string)

	// Il segretario la trova tra le cose da fare, con la domanda e chi l'ha fatta; il membro no.
	var item map[string]any
	for _, it := range c.list(c.seg.do("GET", "/api/v1/todo", nil, http.StatusOK)["meetings"]) {
		if c.obj(it)["kind"] == "meeting_proposal" {
			item = c.obj(it)
		}
	}
	if item == nil || item["id"] != pid || item["key"] != key || !strings.Contains(item["note"].(string), "100.000") || item["context"] != "Comitato investimenti" || item["context_id"] != mid {
		t.Fatalf("voce del segretario: %v", item)
	}
	for _, it := range c.list(c.mem.do("GET", "/api/v1/todo", nil, http.StatusOK)["meetings"]) {
		if c.obj(it)["kind"] == "meeting_proposal" {
			t.Fatalf("il membro non decide le proposte: %v", it)
		}
	}
	// Chi non è del comitato non la aggiunge.
	c.dm.do("POST", "/api/v1/governance/proposals/"+pid+"/add", map[string]any{}, http.StatusForbidden)
	c.mem.do("POST", "/api/v1/governance/proposals/"+pid+"/decline", map[string]any{"note": "no"}, http.StatusForbidden)

	// Il segretario la aggiunge: il punto porta la domanda e la descrizione breve (C37).
	m := c.seg.do("POST", "/api/v1/governance/proposals/"+pid+"/add", map[string]any{}, http.StatusOK)
	items := c.list(m["items"])
	if m["id"] != mid || len(items) != 1 {
		t.Fatalf("punto aggiunto: %v", m)
	}
	pt := c.obj(items[0])
	if pt["element_id"] != id || !strings.Contains(pt["ask"].(string), "100.000") || !strings.Contains(pt["summary"].(string), "archivio dei contratti") {
		t.Fatalf("il punto non porta domanda e descrizione: %v", pt)
	}
	c.seg.do("POST", "/api/v1/governance/proposals/"+pid+"/add", map[string]any{}, http.StatusUnprocessableEntity) // già trattata
	v = c.dm.do("GET", view, nil, http.StatusOK)
	done := c.obj(c.list(v["proposals"])[0])
	if done["status"] != "added" || done["meeting_id"] != mid || done["resolved_by"] != "segretario" {
		t.Fatalf("la proposta dice dove è andata: %v", done)
	}
	for _, it := range c.list(c.seg.do("GET", "/api/v1/todo", nil, http.StatusOK)["meetings"]) {
		if c.obj(it)["kind"] == "meeting_proposal" {
			t.Fatalf("la voce resta dopo l'aggiunta: %v", it)
		}
	}
	if c.auditCount("governance.proposal.create") != 1 || c.auditCount("governance.proposal.add") != 1 {
		t.Fatalf("audit: create %d add %d", c.auditCount("governance.proposal.create"), c.auditCount("governance.proposal.add"))
	}
	// Chi l'ha proposta è avvisato.
	found := false
	for _, n := range c.list(c.dm.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		if p := c.obj(c.obj(n)["payload"]); p["event"] == "proposal_added" {
			found = true
		}
	}
	if !found {
		t.Fatal("chi ha proposto non è avvisato dell'aggiunta")
	}

	// Respinta: serve il motivo e chi ha proposto lo legge.
	r2 := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Badge visitatori", "sponsor_id": c.spo.member,
		"estimate_low_cents": 1_000_000, "estimate_high_cents": 2_000_000}, http.StatusCreated)
	view2 := "/api/v1/governance/requests/" + r2["key"].(string) + "/proposals"
	c.dm.do("POST", view2, map[string]any{"body_id": c.bodyID, "ask": "Presa d'atto."}, http.StatusCreated)
	p2 := c.obj(c.list(c.dm.do("GET", view2, nil, http.StatusOK)["proposals"])[0])["id"].(string)
	c.seg.do("POST", "/api/v1/governance/proposals/"+p2+"/decline", map[string]any{"note": ""}, http.StatusUnprocessableEntity)
	c.seg.do("POST", "/api/v1/governance/proposals/"+p2+"/decline", map[string]any{"note": "Prima serve la stima."}, http.StatusOK)
	got := c.obj(c.list(c.dm.do("GET", view2, nil, http.StatusOK)["proposals"])[0])
	if got["status"] != "declined" || got["resolved_note"] != "Prima serve la stima." {
		t.Fatalf("proposta respinta: %v", got)
	}

	// L'amministratore decide d'ufficio senza essere del comitato.
	r3 := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Portale fornitori", "sponsor_id": c.spo.member,
		"estimate_low_cents": 1_000_000, "estimate_high_cents": 2_000_000}, http.StatusCreated)
	view3 := "/api/v1/governance/requests/" + r3["key"].(string) + "/proposals"
	c.admin.do("POST", view3, map[string]any{"body_id": c.bodyID, "ask": "Via libera."}, http.StatusCreated)
	p3 := c.obj(c.list(c.admin.do("GET", view3, nil, http.StatusOK)["proposals"])[0])["id"].(string)
	c.admin.do("POST", "/api/v1/governance/proposals/"+p3+"/add", map[string]any{}, http.StatusOK)

	// C39: a seduta convocata, il punto aggiunto avvisa i membri e la risposta dice quanti.
	c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/status", map[string]any{"status": "convened"}, http.StatusOK)
	r4 := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Intranet", "sponsor_id": c.spo.member,
		"estimate_low_cents": 1_000_000, "estimate_high_cents": 2_000_000}, http.StatusCreated)
	m = c.seg.do("POST", "/api/v1/governance/meetings/"+mid+"/items", map[string]any{"element": r4["key"]}, http.StatusOK)
	if n, _ := m["notified"].(float64); n < 1 {
		t.Fatalf("avvisati: %v", m["notified"])
	}
	found = false
	for _, n := range c.list(c.mem.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		if p := c.obj(c.obj(n)["payload"]); p["event"] == "agenda_added" && strings.Contains(p["item"].(string), r4["key"].(string)) {
			found = true
		}
	}
	if !found {
		t.Fatal("il membro non è avvisato del punto aggiunto")
	}
}
