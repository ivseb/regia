//go:build devtools

package itest

import (
	"net/http"
	"testing"

	"regia/internal/platform/tenant"
)

func TestResponsabiliIterApprovazione(t *testing.T) {
	e := newRespEnv(t, map[string]tenant.MemberInput{
		"req": {MemberType: "requester", Roles: []string{"requester"}}, "dm": {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"spo": {Roles: []string{"viewer"}}, "nuova": {Roles: []string{"viewer"}}, "iter": {Roles: []string{"viewer"}},
		"nessuno": {Roles: []string{"viewer"}}, "fin": {Roles: []string{"viewer"}},
	})
	adm := e.adm
	req, man, spo, nuova, iter, nessuno := e.as("req"), e.as("dm"), e.as("spo"), e.as("nuova"), e.as("iter"), e.as("nessuno")

	policies := func(u *user) map[string]map[string]any {
		out := map[string]map[string]any{}
		for _, it := range asList(u.do("GET", "/api/v1/approval-policies", nil, http.StatusOK)["items"]) {
			out[asObj(it)["area"].(string)] = asObj(it)
		}
		return out
	}
	all := policies(adm)
	gate, budget := all["process"], all["budget"]
	if gate == nil || budget == nil {
		t.Fatalf("aree attese process e budget: %v", all)
	}
	gateID := gate["id"].(string)
	// Senza responsabili «Lo gestisce» ripiega sui ruoli, come prima.
	for _, m := range asList(gate["managed_by"]) {
		if asObj(m)["owner"] == true {
			t.Fatalf("nessun responsabile vero atteso: %v", gate["managed_by"])
		}
	}
	if policies(iter)["process"]["can_edit"] != false {
		t.Fatal("senza delega non si modifica")
	}

	// Responsabile dell'iter: lo modifica e lo vede tra i responsabili; non tocca gli altri iter.
	o := e.assign("approvals", "approval_policy", gateID, map[string]any{"member_id": e.ids["iter"]})
	got := policies(iter)
	if got["process"]["can_edit"] != true || got["budget"]["can_edit"] != false {
		t.Fatalf("can_edit dopo la delega: stage-gate %v, budget %v", got["process"]["can_edit"], got["budget"]["can_edit"])
	}
	mb := asList(got["process"]["managed_by"])
	if len(mb) != 1 || asObj(mb[0])["name"] != "iter" || asObj(mb[0])["owner"] != true || asObj(mb[0])["kind"] != "person" {
		t.Fatalf("Lo gestisce: %v", mb)
	}
	det := iter.do("GET", "/api/v1/approval-policies/"+gateID, nil, http.StatusOK)
	if det["can_edit"] != true {
		t.Fatalf("dettaglio: %v", det["can_edit"])
	}
	save := map[string]any{"version": det["version"], "rules": det["rules"]}
	// Quattro occhi: il responsabile dell'iter prepara la modifica, non la pubblica da solo (202).
	iter.do("PUT", "/api/v1/approval-policies/"+gateID, save, http.StatusAccepted)
	nessuno.do("PUT", "/api/v1/approval-policies/"+gateID, save, http.StatusForbidden)
	bd := iter.do("GET", "/api/v1/approval-policies/"+budget["id"].(string), nil, http.StatusOK)
	iter.do("PUT", "/api/v1/approval-policies/"+budget["id"].(string), map[string]any{"version": bd["version"], "rules": bd["rules"]}, http.StatusForbidden)

	// Riassegnazione di un passo fermo di quell'iter.
	br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Sponsor uscito", "sponsor_id": spo.member}, http.StatusCreated)
	key, id := br["key"].(string), br["id"].(string)
	req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	for _, to := range []string{"Triage", "Valutazione"} {
		man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	man.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"estimate_low_cents": 2_000_000, "estimate_high_cents": 3_000_000}, http.StatusNoContent)
	budgetApprovato(t, id) // si chiede l'approvazione con il budget approvato (N2)
	for _, to := range []string{"Prioritizzazione", "Approvazione"} {
		man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to}, http.StatusOK)
	}
	step := func(u *user) map[string]any {
		reqs := asList(u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"])
		if len(reqs) != 1 || len(asList(asObj(reqs[0])["steps"])) != 1 {
			t.Fatalf("approvazioni attese: una richiesta con un passo, trovate %v", reqs)
		}
		return asObj(asList(asObj(reqs[0])["steps"])[0])
	}
	st := step(iter)
	if st["can_reassign"] != true || step(nessuno)["can_reassign"] != false {
		t.Fatalf("can_reassign: responsabile %v, altro %v", st["can_reassign"], step(nessuno)["can_reassign"])
	}
	path := "/api/v1/approvals/steps/" + st["id"].(string) + "/reassign"
	body := map[string]any{"member_id": nuova.member, "reason": "Lo sponsor ha lasciato l'azienda"}
	nessuno.do("POST", path, body, http.StatusForbidden)
	iter.do("POST", path, body, http.StatusNoContent)

	// Revoca: niente più modifica né riassegnazione.
	e.revoke(o)
	if policies(iter)["process"]["can_edit"] != false {
		t.Fatal("dopo la revoca non si modifica")
	}
	iter.do("PUT", "/api/v1/approval-policies/"+gateID, save, http.StatusForbidden)
	if step(iter)["can_reassign"] != false {
		t.Fatal("dopo la revoca non si riassegna")
	}

	// Responsabile di tutte le approvazioni (area): gestisce ogni iter.
	e.assign("approvals", "", "", map[string]any{"member_id": e.ids["fin"]})
	fin := e.as("fin")
	if g := policies(fin); g["process"]["can_edit"] != true || g["budget"]["can_edit"] != true {
		t.Fatalf("responsabile dell'area: %v", g)
	}
}
