//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

// campPhases sono le fasi di partenza con la raccolta nei giorni indicati, contati da oggi.
func campPhases(from, to int) []map[string]any {
	day := func(n int) string { return time.Now().UTC().AddDate(0, 0, n).Format("2006-01-02") }
	return []map[string]any{
		{"key": "collect", "label": "Raccolta idee", "starts_on": day(from), "ends_on": day(to)},
		{"key": "consolidate", "label": "Consolidamento", "starts_on": day(to + 1), "ends_on": day(to + 30)},
	}
}

// openCampaign crea e apre la campagna dell'esercizio con la raccolta nei giorni indicati.
func (c *campEnv) openCampaign(from, to int) (path string) {
	id := c.dm.do("POST", "/api/v1/demand/campaigns", map[string]any{"fiscal_year_id": c.fy, "title": "Campagna 2027", "phases": campPhases(from, to)}, http.StatusCreated)["id"].(string)
	path = "/api/v1/demand/campaigns/" + id
	c.dm.do("POST", path+"/open", nil, http.StatusOK)
	return path
}

func (c *campEnv) draft(title string, mandatory bool) (key, id string) {
	r := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "is_mandatory": mandatory}, http.StatusCreated)
	return r["key"].(string), r["id"].(string)
}

// Con la regola accesa una richiesta si invia solo durante la raccolta: prima e dopo resta in bozza e la persona lo legge
// prima di premere. Obblighi normativi, richieste già inviate e bozze annullate non aspettano nessuno.
func TestCampaignLimitsSubmissionsToCollection(t *testing.T) {
	c := newCampEnv(t)
	base := c.openCampaign(10, 20)
	send := func(id string, want int) rawResp {
		t.Helper()
		r := c.dm.doRaw("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"})
		if r.status != want {
			t.Fatalf("invio: %d %s, atteso %d", r.status, r.body, want)
		}
		return r
	}
	sentBefore, sentID := c.draft("Prima della regola", false)
	send(sentID, http.StatusOK) // la regola è spenta finché nessuno la accende
	if camp := c.dm.do("GET", base, nil, http.StatusOK); camp["hold_submissions"] != false || camp["hold_budgets"] != false {
		t.Fatalf("le regole nascono spente: %v %v", camp["hold_submissions"], camp["hold_budgets"])
	}
	editor := c.e.member("soloeditor", tenant.MemberInput{Roles: []string{"editor"}})
	editor.do("PATCH", base, map[string]any{"hold_submissions": true}, http.StatusForbidden)
	c.dm.do("PATCH", base, map[string]any{"hold_submissions": true}, http.StatusOK)

	key, id := c.draft("Fuori periodo", false)
	if r := send(id, http.StatusUnprocessableEntity); !strings.Contains(string(r.body), "Campagna 2027") {
		t.Fatalf("il motivo dice quale campagna: %s", r.body)
	}
	blocked := false
	for _, tr := range c.dm.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["transitions"].([]any) {
		if asObj(tr)["to"] != "Inviata" {
			continue
		}
		for _, g := range asList(asObj(tr)["gates"]) {
			blocked = blocked || asObj(g)["key"] == "collection_period" && asObj(g)["passed"] == false
		}
	}
	if !blocked || state(t, c.dm, key) != "Bozza" {
		t.Fatalf("il blocco si vede prima del clic (%v) e la richiesta resta in bozza (%s)", blocked, state(t, c.dm, key))
	}

	_, law := c.draft("Obbligo di legge", true)
	send(law, http.StatusOK)
	c.dm.do("POST", "/api/v1/elements/"+sentID+"/transitions", map[string]any{"to": "Bozza", "comment": "Manca il perimetro"}, http.StatusOK)
	send(sentID, http.StatusOK)
	if st := state(t, c.dm, sentBefore); st != "Inviata" {
		t.Fatalf("una richiesta tornata indietro si rimanda: %s", st)
	}

	// Dal portale: la fascia lo dice, la bozza non si perde.
	strip := asObj(c.req.do("GET", "/api/v1/demand/campaigns/current", nil, http.StatusOK)["campaign"])
	if p := asObj(strip["submissions"]); p["closed"] != true || p["starts_on"] == nil {
		t.Fatalf("la fascia dice quando si invia: %v", strip)
	}
	dr := c.req.do("POST", "/api/v1/portal/drafts", map[string]any{"type": "business_request", "title": "Dal portale",
		"data": map[string]any{"description": "Serve un cruscotto."}}, http.StatusCreated)["id"].(string)
	c.req.do("POST", "/api/v1/portal/drafts/"+dr+"/submit", nil, http.StatusUnprocessableEntity)

	// Dentro le date si invia; dopo, di nuovo no.
	c.dm.do("PATCH", base, map[string]any{"phases": campPhases(0, 5)}, http.StatusOK)
	c.req.do("POST", "/api/v1/portal/drafts/"+dr+"/submit", nil, http.StatusCreated)
	c.dm.do("PATCH", base, map[string]any{"phases": campPhases(-9, -1)}, http.StatusOK)
	send(id, http.StatusUnprocessableEntity)

	// La regola ha bisogno delle date, e finisce con la campagna.
	noDates := campPhases(0, 5)
	noDates[0]["starts_on"], noDates[0]["ends_on"] = nil, nil
	c.dm.do("PATCH", base, map[string]any{"phases": noDates}, http.StatusUnprocessableEntity)
	c.admin.do("POST", base+"/close", map[string]any{}, http.StatusOK)
	send(id, http.StatusOK)
}

// Con la regola accesa i budget dell'anno si preparano ma non vanno in approvazione finché la campagna è aperta: prima le
// richieste si confrontano. Un altro anno, un obbligo normativo e i budget già inviati non aspettano.
func TestCampaignHoldsBudgetsUntilClosed(t *testing.T) {
	c := newCampEnv(t)
	base := c.openCampaign(-9, -1)
	c.dm.do("PATCH", base, map[string]any{"hold_budgets": true}, http.StatusOK)
	var cat, other string
	if err := testDB.Owner.QueryRow(t.Context(), `insert into cost_categories (tenant_id, name, nature) values ($1, 'Consulenza', 'opex') returning id::text`, c.e.tenantID).Scan(&cat); err != nil {
		t.Fatal(err)
	}
	if err := testDB.Owner.QueryRow(t.Context(), `insert into fiscal_years (tenant_id, name, start_date, end_date) values ($1, '2028', '2028-01-01', '2028-12-31') returning id::text`, c.e.tenantID).Scan(&other); err != nil {
		t.Fatal(err)
	}
	sheet := func(key, year, action string, want int) map[string]any {
		t.Helper()
		return c.admin.do("PUT", "/api/v1/demand/requests/"+key+"/budget", map[string]any{"fiscal_year_id": year, "action": action,
			"lines": []map[string]any{{"cost_category_id": cat, "amount_cents": 1000}}}, want)
	}
	key, _ := c.draft("In gara", false)
	if w := asObj(sheet(key, c.fy, "save", http.StatusOK)["waiting"]); w["campaign"] != "Campagna 2027" {
		t.Fatalf("la pagina dice che cosa si aspetta: %v", w)
	}
	sheet(key, c.fy, "send", http.StatusUnprocessableEntity)
	if s := c.admin.do("GET", "/api/v1/demand/requests/"+key+"/budget?fiscal_year_id="+c.fy, nil, http.StatusOK); asObj(s["budget"])["status"] != "draft" {
		t.Fatalf("il budget resta in bozza: %v", s["budget"])
	}
	next, _ := c.draft("L'anno dopo", false)
	sheet(next, other, "send", http.StatusOK)
	law, _ := c.draft("Obbligo di legge", true)
	if s := sheet(law, c.fy, "save", http.StatusOK); s["waiting"] != nil {
		t.Fatalf("un obbligo normativo non aspetta: %v", s["waiting"])
	}
	sheet(law, c.fy, "send", http.StatusOK)

	c.admin.do("POST", base+"/close", map[string]any{}, http.StatusOK)
	if s := sheet(key, c.fy, "send", http.StatusOK); s["waiting"] != nil || asObj(s["budget"])["status"] == "draft" {
		t.Fatalf("a campagna chiusa il budget parte: %v", s)
	}
	if n := c.auditN(t, "demand.campaign.update"); n != 1 {
		t.Fatalf("la regola accesa resta nel registro: %d", n)
	}
}
