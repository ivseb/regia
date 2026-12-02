package itest

import (
	"context"
	"net/http"
	"testing"
)

// Ruoli con motivazione (rifiniture dopo la quarta ondata): chi sostituisce o toglie qualcuno da un ruolo
// scrive perché; la motivazione resta nella storia e nel registro. Assegnare un ruolo vuoto, aggiungere un
// titolare accanto agli altri o riassegnare chi c'è già non la chiede.
func TestRuoliMotivazione(t *testing.T) {
	e := newRuoliEnv(t, "ruom")
	u := e.users
	br := u["admin"].do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo CRM commerciale", "sponsor_id": u["sponsor"].member}, http.StatusCreated)
	key, id := br["key"].(string), br["id"].(string)
	base := "/api/v1/elements/" + key

	// Ruolo vuoto e titolari in più: niente motivazione.
	u["dm"].do("PUT", base+"/stakeholders/business_owner", map[string]any{"member_id": u["altro"].member}, http.StatusOK)
	u["dm"].do("PUT", base+"/stakeholders/architect", map[string]any{"member_id": u["pm"].member}, http.StatusOK)
	u["dm"].do("PUT", base+"/stakeholders/architect", map[string]any{"member_id": u["editor"].member}, http.StatusOK)
	// Riassegnare a chi ha già il ruolo non toglie niente a nessuno.
	u["dm"].do("PUT", base+"/stakeholders/sponsor", map[string]any{"member_id": u["sponsor"].member}, http.StatusOK)

	// Sostituire lo sponsor la chiede.
	r := u["dm"].do("PUT", base+"/stakeholders/sponsor", map[string]any{"member_id": u["pm"].member}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.stakeholder_reason" {
		t.Fatalf("sostituzione senza motivazione: %v", r)
	}
	u["dm"].do("PUT", base+"/stakeholders/sponsor", map[string]any{"member_id": u["pm"].member, "reason": "   "}, http.StatusUnprocessableEntity)
	r = u["dm"].do("PUT", base+"/stakeholders/sponsor", map[string]any{"member_id": u["pm"].member, "reason": "Lo sponsor passa alla direzione IT"}, http.StatusOK)
	if h := holders(r, "sponsor"); len(h) != 1 || h[0] != u["pm"].member {
		t.Fatalf("sponsor sostituito: %v", h)
	}
	// Anche «replace» su un ruolo con più titolari.
	u["dm"].do("PUT", base+"/stakeholders/architect", map[string]any{"member_id": u["altro"].member, "replace": true}, http.StatusUnprocessableEntity)

	// Togliere la chiede: nel corpo o nel parametro.
	del := base + "/stakeholders/architect?member_id="
	u["dm"].do("DELETE", del+u["pm"].member, nil, http.StatusUnprocessableEntity)
	u["dm"].do("DELETE", del+u["pm"].member, map[string]any{"reason": "Non segue più l'architettura"}, http.StatusOK)
	r = u["dm"].do("DELETE", del+u["editor"].member+"&reason=Cambio+di+team", nil, http.StatusOK)
	if h := holders(r, "architect"); len(h) != 0 {
		t.Fatalf("architetti rimasti: %v", h)
	}

	// La storia dice perché.
	reasons := map[string][]string{}
	for _, a := range u["admin"].do("GET", "/api/v1/elements/"+id+"/activity", nil, http.StatusOK)["items"].([]any) {
		m := a.(map[string]any)
		if added, _ := m["added"].(map[string]any); added != nil && added["reason"] != nil {
			reasons[m["kind"].(string)] = append(reasons[m["kind"].(string)], added["reason"].(string))
		}
	}
	if len(reasons["stakeholder"]) != 1 || reasons["stakeholder"][0] != "Lo sponsor passa alla direzione IT" ||
		len(reasons["stakeholder_removed"]) != 2 || reasons["stakeholder_removed"][1] != "Cambio di team" {
		t.Fatalf("motivazioni nella storia: %v", reasons)
	}

	// Il registro anche.
	var n int
	if err := needDB(t).Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and entity_id::text = $2
		and action in ('element.stakeholder.set', 'element.stakeholder.remove') and payload->>'reason' <> ''`, e.ten.TenantID, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Fatalf("voci del registro con la motivazione: %d", n)
	}
}
