//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
)

// verifies dà a chi sta nel team il compito di conoscere il lavoro, e gli fa confermare la stima di adesso.
func (c *closingEnv) verifies(key string, low, high int64) {
	c.t.Helper()
	c.admin.do("PUT", "/api/v1/elements/"+c.ids[key]+"/stakeholders/it_contact", map[string]any{"member_id": c.team.member}, http.StatusOK)
	c.admin.do("PATCH", "/api/v1/demand/requests/"+c.ids[key], map[string]any{"estimate_low_cents": low, "estimate_high_cents": high}, http.StatusNoContent)
	c.team.do("PUT", "/api/v1/demand/requests/"+c.ids[key]+"/estimate-check", map[string]any{"verified": true, "low_cents": low, "high_cents": high}, http.StatusNoContent)
}

func (c *closingEnv) censusRow(key string) map[string]any {
	c.t.Helper()
	return rowWith(c.admin.do("GET", c.camp+"/census", nil, http.StatusOK)["items"], "key", key)
}

// Accanto alla proposta si legge la stima, chi l'ha verificata e se l'importo sta sotto il minimo; zero vuol dire «non ora».
func TestCensusShowsEstimateBesideProposal(t *testing.T) {
	c := newClosingEnv(t)
	c.verifies(c.estimated, 9_500_000, 11_000_000)
	r := c.censusRow(c.estimated)
	if i64(r["estimate_low_cents"]) != 9_500_000 || i64(r["estimate_high_cents"]) != 11_000_000 || r["estimate_check"] != "verified" || r["verified_by"] == "" || r["below_min"] != true {
		t.Fatalf("90.000 € su una stima che parte da 95.000 €: %v", r)
	}
	if r := c.censusRow(c.left); r["below_min"] != false || r["estimate_check"] != "unverified" {
		t.Fatalf("zero è «non ora», e la stima non l'ha letta nessuno: %v", r)
	}
	c.propose(c.estimated, 9_500_000, 0, "La parte delle foto")
	if r := c.censusRow(c.estimated); r["below_min"] != false {
		t.Fatalf("al minimo non è sotto: %v", r)
	}
	c.admin.do("PATCH", "/api/v1/demand/requests/"+c.ids[c.estimated], map[string]any{"estimate_high_cents": 12_000_000}, http.StatusNoContent)
	if r := c.censusRow(c.estimated); r["estimate_check"] != "changed" || r["verified_by"] != nil {
		t.Fatalf("cambiata dopo la verifica: %v", r)
	}
}

// Chi ha verificato la stima sa alla chiusura che la richiesta riceve meno, e finché il budget non è firmato può dire che non
// basta, anche dove la stima non si cambia più: chi firma lo legge prima di firmare.
func TestVerifierObjectsWhenCampaignGivesLess(t *testing.T) {
	c := newClosingEnv(t)
	id := c.ids[c.estimated]
	c.verifies(c.estimated, 9_500_000, 11_000_000)
	c.verifies(c.left, 9_000_000, 10_000_000)
	check := func() map[string]any {
		t.Helper()
		return asObj(c.team.do("GET", "/api/v1/elements/"+id+"/summary", nil, http.StatusOK)["estimate_check"])
	}
	if check()["can_object"] != nil {
		t.Fatal("a campagna aperta gli importi sono ancora proposte")
	}
	c.admin.do("POST", c.camp+"/close", map[string]any{"note": "La seduta è finita prima"}, http.StatusOK)
	var told []map[string]any
	for _, it := range asList(c.team.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		if p := asObj(asObj(it)["payload"]); p["event"] == "campaign_short" {
			told = append(told, p)
			if text, _ := asObj(it)["text"].(string); !strings.Contains(text, "Hai verificato tu la stima") {
				t.Fatalf("la pagina delle attività riceve la frase da mostrare: %v", it)
			}
		}
	}
	if len(told) != 1 || i64(told[0]["amount_cents"]) != 9_000_000 || i64(told[0]["asked_cents"]) != 11_000_000 || told[0]["note"] != "La parte delle foto" {
		t.Fatalf("un avviso solo, per chi riceve meno e non per chi è rimasto fuori: %v", told)
	}
	if check()["can_object"] != true {
		t.Fatalf("può dire che non basta: %v", check())
	}
	url := "/api/v1/demand/requests/" + id + "/estimate-proposal"
	// La stima può essere ancora quella: è il lavoro che con quei soldi non si fa.
	c.team.do("PUT", url, map[string]any{"low_cents": 9_500_000, "high_cents": 11_000_000, "reason": "Senza le foto mancano comunque 5.000 €"}, http.StatusNoContent)
	if k := check(); k["verified"] != true || asObj(k["proposal"])["same"] != true || asObj(k["proposal"])["can_decide"] != false || k["can_object"] != nil {
		t.Fatalf("la stima resta confermata e non c'è niente da scegliere: %v", k)
	}
	c.ask(c.estimated, "send", 9_000_000, 0, http.StatusOK)
	review := c.admin.do("GET", "/api/v1/approvals/steps/"+c.budgetStep(c.estimated)+"/budget", nil, http.StatusOK)
	if p := asObj(asObj(review["basis"])["objection"]); p["reason"] != "Senza le foto mancano comunque 5.000 €" {
		t.Fatalf("chi firma legge che non basta: %v", review["basis"])
	}
	c.signBudget(c.estimated, asObj(review["budget"])["id"].(string))
	if k := check(); k["proposal"] != nil || k["can_object"] != nil {
		t.Fatalf("a budget firmato non si discute più: %v", k)
	}
}

// budgetStep è il passo di firma aperto sul budget della richiesta.
func (c *closingEnv) budgetStep(key string) string {
	c.t.Helper()
	var step string
	if err := testDB.Owner.QueryRow(c.t.Context(), `select s.id::text from approval_steps s join budgets b on b.approval_request_id = s.request_id
		where b.element_id = $1 and s.decision = 'pending' order by s.ordinal limit 1`, c.ids[key]).Scan(&step); err != nil {
		c.t.Fatal(err)
	}
	return step
}
