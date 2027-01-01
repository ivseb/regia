//go:build devtools

package itest

import (
	"net/http"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

// closingEnv è una campagna sui soldi del fondo, prima del consolidamento, con una richiesta che ha già il budget scritto e
// due che hanno solo la stima.
type closingEnv struct {
	*fundEnv
	camp, written, estimated, left string
	ids                            map[string]string
}

func newClosingEnv(t *testing.T) *closingEnv {
	c := &closingEnv{fundEnv: newFundEnv(t, "chiusura"), ids: map[string]string{}}
	add := func(title string, estimate int64) string {
		key, id := c.requestWithUnit(title, c.dsv)
		if _, err := testDB.Owner.Exec(t.Context(), `update ext_demand set estimate_low_cents = $2, estimate_high_cents = $2 where element_id = $1`, id, estimate); err != nil {
			t.Fatal(err)
		}
		c.ids[key] = id
		return key
	}
	c.written, c.estimated, c.left = add("App cliente", 35_000_000), add("Raccolta dei documenti", 11_000_000), add("Previsione della cassa", 10_000_000)
	c.camp = "/api/v1/demand/campaigns/" + c.admin.do("POST", "/api/v1/demand/campaigns", map[string]any{"fiscal_year_id": c.fy, "title": "Campagna 2098",
		"phases": campPhases(-9, 5)}, http.StatusCreated)["id"].(string)
	c.admin.do("PATCH", c.camp, map[string]any{"hold_budgets": true}, http.StatusOK)
	c.admin.do("POST", c.camp+"/open", nil, http.StatusOK)
	for _, id := range c.ids {
		c.admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	}
	c.admin.do("POST", c.camp+"/candidates", map[string]any{"refs": []string{c.written, c.estimated, c.left}}, http.StatusOK)
	c.ask(c.written, "save", 20_000_000, 15_000_000, http.StatusOK)
	c.propose(c.written, 15_000_000, 0, "Le notifiche personalizzate")
	c.propose(c.estimated, 9_000_000, 0, "La parte delle foto")
	c.propose(c.left, 0, 0, "Il beneficio non è misurato")
	return c
}

func (c *closingEnv) propose(key string, now, later int64, note string) {
	c.t.Helper()
	c.admin.do("PUT", c.camp+"/proposals/"+c.ids[key], map[string]any{"amount_cents": now, "later_cents": later, "note": note}, http.StatusOK)
}

func (c *closingEnv) sheet(key string) map[string]any {
	c.t.Helper()
	return c.fin.do("GET", "/api/v1/demand/requests/"+key+"/budget?fiscal_year_id="+c.fy, nil, http.StatusOK)
}

// refuses controlla che la chiamata sia rifiutata con quel motivo.
func (c *closingEnv) refuses(u *user, path string, body map[string]any, code string) {
	c.t.Helper()
	if r := u.do("POST", c.camp+path, body, http.StatusUnprocessableEntity); r["code"] != code {
		c.t.Fatalf("atteso %s: %v", code, r)
	}
}

// Prima del consolidamento la pagina dice da quando si chiude; chi amministra può farlo prima, ma scrive perché. Una richiesta
// rimasta fuori si sposta con il motivo scritto nella gara.
func TestCampaignClosesEarlyOnlyWithReason(t *testing.T) {
	c := newClosingEnv(t)
	email := "pmo@" + c.slug + ".test"
	if _, err := tenant.AddMember(t.Context(), c.d, tenant.MemberInput{TenantSlug: c.slug, Email: email, Name: "pmo", Password: testPassword,
		Roles: []string{"portfolio_manager"}}); err != nil {
		t.Fatal(err)
	}
	pmo := login(t, c.url, email, testPassword)
	from := time.Now().UTC().AddDate(0, 0, 6).Format(time.DateOnly)
	if x := pmo.do("GET", c.camp, nil, http.StatusOK); x["closes_from"] != from || x["can_close_early"] != false {
		t.Fatalf("la pagina dice da quando si chiude: %v %v", x["closes_from"], x["can_close_early"])
	}
	if x := c.admin.do("GET", c.camp, nil, http.StatusOK); x["closes_from"] != from || x["can_close_early"] != true {
		t.Fatalf("chi amministra può chiudere prima: %v %v", x["closes_from"], x["can_close_early"])
	}
	c.refuses(pmo, "/close", map[string]any{"note": "Abbiamo finito"}, "validation.campagna.close_too_early")
	c.refuses(c.admin, "/close", map[string]any{"note": "  "}, "validation.campagna.early_reason")

	const to = "Bozza"
	res := c.admin.do("POST", c.camp+"/close", map[string]any{"note": "La seduta è finita prima", "move_over_to": to}, http.StatusOK)
	if len(asList(res["moved"])) != 1 || asList(res["moved"])[0] != c.left || state(t, c.admin, c.left) != to {
		t.Fatalf("si sposta solo chi è rimasto fuori: %v %v", res["moved"], res["skipped"])
	}
	var n int
	if err := testDB.Owner.QueryRow(t.Context(), `select count(*) from activities where element_id = $1 and kind = 'state' and added->>'comment' = 'Il beneficio non è misurato'`, c.ids[c.left]).Scan(&n); err != nil || n != 1 {
		t.Fatalf("il motivo è quello della gara: %d %v", n, err)
	}
	if x := pmo.do("GET", c.camp, nil, http.StatusOK); x["closes_from"] != nil || asObj(res["baseline"])["note"] != "La seduta è finita prima" {
		t.Fatalf("il perché resta nella fotografia: %v", res["baseline"])
	}
}

// Ciò che la campagna ha deciso vale anche per chi scrive il budget dopo: lo legge chi lo scrive e chi lo firma. Finché nessun
// budget è partito la campagna si riapre, e le bozze tornano a quanto la richiesta chiedeva.
func TestCampaignDecisionOutlivesClosing(t *testing.T) {
	c := newClosingEnv(t)
	if s := c.sheet(c.estimated); s["decided"] != nil {
		t.Fatalf("a campagna aperta non è deciso niente: %v", s["decided"])
	}
	note := map[string]any{"note": "La seduta è finita prima"}
	c.admin.do("POST", c.camp+"/close", note, http.StatusOK)
	d := asObj(c.sheet(c.estimated)["decided"])
	if d["inside"] != true || i64(d["amount_cents"]) != 9_000_000 || i64(d["asked_cents"]) != 11_000_000 || d["campaign"] != "Campagna 2098" || d["fund_id"] != c.fund || d["note"] != "La parte delle foto" {
		t.Fatalf("chi scrive il budget legge quanto è stato deciso: %v", d)
	}
	if d := asObj(c.sheet(c.left)["decided"]); d["inside"] != false || i64(d["amount_cents"]) != 0 {
		t.Fatalf("chi è rimasto fuori lo legge: %v", d)
	}
	amounts := func(when string, now, later int64) {
		t.Helper()
		if b := asObj(c.sheet(c.written)["budget"]); i64(b["total_cents"]) != now || i64(b["later_cents"]) != later {
			t.Fatalf("%s: %v e %v", when, b["total_cents"], b["later_cents"])
		}
	}
	amounts("chiusa, la bozza prende la proposta", 15_000_000, 0)

	why := map[string]any{"reason": "Mancava una richiesta"}
	c.sponsor.do("POST", c.camp+"/reopen", why, http.StatusForbidden)
	c.refuses(c.admin, "/reopen", map[string]any{"reason": " "}, "validation.campagna.reopen_reason")
	x := c.admin.do("POST", c.camp+"/reopen", why, http.StatusOK)
	if x["status"] != "open" || x["closed_at"] != nil || len(asList(c.admin.do("GET", c.camp+"/baselines", nil, http.StatusOK)["items"])) != 1 {
		t.Fatalf("riaperta, con la fotografia di prima: %v", x)
	}
	amounts("riaperta, la bozza torna a quanto chiedeva", 20_000_000, 15_000_000)
	c.refuses(c.admin, "/reopen", why, "validation.campagna.not_closed")
	c.propose(c.estimated, 10_000_000, 0, "Solo una parte delle foto")

	c.admin.do("POST", c.camp+"/close", note, http.StatusOK)
	s := c.ask(c.estimated, "send", 11_000_000, 0, http.StatusOK)
	if d := asObj(s["decided"]); i64(d["amount_cents"]) != 10_000_000 {
		t.Fatalf("vale l'ultima chiusura: %v", d)
	}
	var step string
	if err := testDB.Owner.QueryRow(t.Context(), `select s.id::text from approval_steps s join budgets b on b.approval_request_id = s.request_id where b.element_id = $1 limit 1`,
		c.ids[c.estimated]).Scan(&step); err != nil {
		t.Fatal(err)
	}
	if d := asObj(c.admin.do("GET", "/api/v1/approvals/steps/"+step+"/budget", nil, http.StatusOK)["decided"]); i64(d["amount_cents"]) != 10_000_000 {
		t.Fatalf("chi firma vede quanto era stato deciso: %v", d)
	}
	if x := c.admin.do("GET", c.camp, nil, http.StatusOK); i64(x["budgets_sent"]) != 1 {
		t.Fatalf("la pagina dice perché non si riapre: %v", x["budgets_sent"])
	}
	c.refuses(c.admin, "/reopen", why, "validation.campagna.reopen_sent")
}
