//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Il cruscotto della parte: chi la segue ritrova le sue parti su tutti i progetti, collega i rischi della sua
// area (che chi coordina vede nella panoramica), aggiunge e consegna i suoi deliverable. Chi non la segue no.
func TestCruscottoDellaParte(t *testing.T) {
	e := newDpEnv(t, "cru")
	admin, lead, area, altro := e.users["admin"], e.users["lead"], e.users["estraneo"], e.users["membro"]
	team := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Area sinistri", "lead_id": lead.member}, http.StatusCreated)
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Progetto a parti", "template": "agile", "no_phases": true}, http.StatusCreated)
	pk := prj["key"].(string)
	wp := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Area sinistri",
		"delivery_mode": "waterfall", "team_id": team["id"], "start": "2027-01-11", "end": "2027-03-26"}, http.StatusCreated)
	wpID, wpKey := wp["id"].(string), wp["key"].(string)
	for _, step := range []struct {
		u  *user
		to string
	}{{admin, "Proposto"}, {lead, "Accettato"}} {
		step.u.do("POST", "/api/v1/elements/"+wpID+"/transitions", map[string]any{"to": step.to}, http.StatusOK)
	}
	lead.do("PUT", "/api/v1/elements/"+wpKey+"/stakeholders/area_pm", map[string]any{"member_id": area.member}, http.StatusOK)
	area.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "milestone", "parent_id": wpID, "title": "Collaudo dell'area", "date": "2027-03-12"}, http.StatusCreated)

	// --- Le parti che seguo -------------------------------------------------------------------------
	mine := area.do("GET", "/api/v1/project-parts/mine", nil, http.StatusOK)["parts"].([]any)
	if len(mine) != 1 {
		t.Fatalf("chi segue la parte la ritrova tra le sue: %v", mine)
	}
	m := mine[0].(map[string]any)
	if m["key"] != wpKey || m["project"].(map[string]any)["key"] != pk || m["accepted"] != true || m["end"] != "2027-03-26" {
		t.Fatalf("la parte che seguo: %v", m)
	}
	if nm, _ := m["next_milestone"].(map[string]any); nm == nil || nm["title"] != "Collaudo dell'area" || nm["date"] != "2027-03-12" {
		t.Fatalf("la prossima milestone della parte: %v", m["next_milestone"])
	}
	if got := altro.do("GET", "/api/v1/project-parts/mine", nil, http.StatusOK)["parts"].([]any); len(got) != 0 {
		t.Fatalf("chi non segue parti non ne ha: %v", got)
	}
	if got := lead.do("GET", "/api/v1/project-parts/mine", nil, http.StatusOK)["parts"].([]any); len(got) != 1 {
		t.Fatalf("anche il referente del team ritrova la parte: %v", got)
	}

	// --- I rischi della parte -----------------------------------------------------------------------
	rk := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Il perito non ha copertura di rete in cantina"}, http.StatusCreated)
	rkKey := rk["key"].(string)
	altro.do("POST", "/api/v1/risks/"+rkKey+"/links", map[string]any{"target": wpKey}, http.StatusForbidden)
	area.do("POST", "/api/v1/risks/"+rkKey+"/links", map[string]any{"target": wpKey}, http.StatusOK)
	board := area.do("GET", "/api/v1/plan-items/"+wpID+"/part/board", nil, http.StatusOK)
	if rs := board["risks"].([]any); len(rs) != 1 || rs[0].(map[string]any)["key"] != rkKey || board["can_link_risk"] != true || board["can_see_money"] != true {
		t.Fatalf("il cruscotto di chi segue la parte: %v", board)
	}
	if b := altro.do("GET", "/api/v1/plan-items/"+wpID+"/part/board", nil, http.StatusOK); b["can_link_risk"] != false || b["can_see_money"] != false || len(b["months"].([]any)) != 0 {
		t.Fatalf("chi non segue la parte non collega rischi e non vede i conti: %v", b)
	}
	// Chi coordina ritrova il rischio dell'area nella panoramica del progetto.
	found := false
	for _, r := range admin.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)["risks"].([]any) {
		if r.(map[string]any)["key"] == rkKey {
			found = true
		}
	}
	if !found {
		t.Fatal("il rischio della parte deve comparire nella panoramica del progetto")
	}
	if got := area.do("GET", "/api/v1/project-parts/mine", nil, http.StatusOK)["parts"].([]any)[0].(map[string]any)["open_risks"]; got != float64(1) {
		t.Fatalf("i rischi aperti della parte che seguo: %v", got)
	}

	// --- La variazione la chiede anche chi segue la parte ------------------------------------------
	admin.do("POST", "/api/v1/projects/"+pk+"/baselines", map[string]any{"note": "Prima baseline"}, http.StatusCreated)
	if plan := area.do("GET", "/api/v1/projects/"+pk+"/plan", nil, http.StatusOK); plan["can_edit"] != false || plan["can_ask_change"] != true {
		t.Fatalf("chi segue una parte non modifica il piano ma può chiedere una variazione: %v %v", plan["can_edit"], plan["can_ask_change"])
	}
	altro.do("POST", "/api/v1/projects/"+pk+"/change-requests", map[string]any{"reason": "Non seguo nulla"}, http.StatusForbidden)
	area.do("POST", "/api/v1/projects/"+pk+"/change-requests", map[string]any{"reason": "Il collaudo con i periti richiede due settimane in più", "proposed_end": "2027-04-09"}, http.StatusCreated)

	// --- I deliverable della parte ------------------------------------------------------------------
	altro.do("POST", "/api/v1/plan-items/"+wpID+"/deliverables", map[string]any{"title": "Non è mio"}, http.StatusForbidden)
	v := area.do("POST", "/api/v1/plan-items/"+wpID+"/deliverables", map[string]any{"title": "Manuale del perito", "due": "2027-03-05"}, http.StatusCreated)
	ds := v["deliverables"].([]any)
	if len(ds) != 1 || v["can_add_deliverable"] != true || v["can_deliver"] != true || v["can_decide"] != false {
		t.Fatalf("chi segue la parte aggiunge e consegna, non accetta: %v", v)
	}
	dID := ds[0].(map[string]any)["id"].(string)
	altro.do("POST", "/api/v1/deliverables/"+dID+"/deliver", map[string]any{"note": ""}, http.StatusForbidden)
	v = area.do("POST", "/api/v1/deliverables/"+dID+"/deliver", map[string]any{"note": "Prima stesura"}, http.StatusOK)
	if st := v["deliverables"].([]any)[0].(map[string]any)["status"]; st != "delivered" {
		t.Fatalf("deliverable consegnato da chi segue la parte: %v", st)
	}
}
