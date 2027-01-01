//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// Con una campagna aperta o chiusa la graduatoria riporta quello che ha deciso la gara: la linea di taglio, che somma le stime
// su un altro importo, direbbe il contrario. Dopo la chiusura vale la fotografia, non i conti rifatti sulle bozze già ridotte.
func TestRankingFollowsCampaign(t *testing.T) {
	c := newClosingEnv(t)
	ranking := func() (map[string]any, map[string]map[string]any) {
		t.Helper()
		rk := asObj(c.admin.do("GET", "/api/v1/portfolio/control-room", nil, http.StatusOK)["ranking"])
		rows := map[string]map[string]any{}
		for _, it := range asList(rk["items"]) {
			rows[asObj(it)["key"].(string)] = asObj(it)
		}
		return rk, rows
	}
	outside, _ := c.requestWithUnit("Arrivata dopo", c.dsv)
	check := func(when, status string) {
		t.Helper()
		rk, rows := ranking()
		camp := asObj(rk["campaign"])
		if camp["status"] != status || camp["fund"] != "Fondo progetti" || i64(camp["inside_cents"]) != 24_000_000 || i64(camp["remaining_cents"]) != 86_000_000 ||
			i64(camp["inside_count"]) != 2 || i64(camp["not_now_count"]) != 1 || rk["cut"] != nil {
			t.Fatalf("%s: la campagna e nessuna linea di taglio: %v %v", when, camp, rk["cut"])
		}
		if r := asObj(rows[c.written]["race"]); r["outcome"] != "inside" || i64(r["amount_cents"]) != 15_000_000 || i64(r["asked_cents"]) != 20_000_000 || rows[c.written]["funded"] != true {
			t.Fatalf("%s: chi ottiene meno di quanto chiede: %v", when, r)
		}
		if r := asObj(rows[c.left]["race"]); r["outcome"] != "not_now" || r["note"] != "Il beneficio non è misurato" || rows[c.left]["funded"] != false {
			t.Fatalf("%s: chi resta fuori, con il perché: %v", when, r)
		}
		if r := rows[outside]; r != nil && (r["race"] != nil || r["funded"] != nil) {
			t.Fatalf("%s: chi non è in gara non è né dentro né fuori: %v", when, r)
		}
	}
	check("aperta", "open")
	if rk := c.admin.do("GET", "/api/v1/portfolio/ranking?budget_cents=1000000", nil, http.StatusOK); rk["campaign"] != nil || rk["cut"] == nil {
		t.Fatalf("una prova con un altro budget resta una prova: %v", rk["campaign"])
	}
	c.admin.do("POST", c.camp+"/close", map[string]any{"note": "La seduta è finita prima"}, http.StatusOK)
	check("chiusa", "closed")
	rank := asObj(c.admin.do("GET", "/api/v1/elements/"+c.written+"/summary", nil, http.StatusOK)["rank"])
	if asObj(rank["campaign"])["status"] != "closed" || i64(asObj(rank["race"])["asked_cents"]) != 20_000_000 {
		t.Fatalf("lo dice anche la pagina della richiesta: %v", rank)
	}
}

// Alla chiusura, e non prima, chi ha chiesto e lo sponsor leggono com'è andata la loro richiesta.
func TestCampaignTellsRequesterAndSponsorAtClosing(t *testing.T) {
	c := newClosingEnv(t)
	for key, role := range map[string]string{c.written: "requester", c.left: "sponsor"} {
		if _, err := testDB.Owner.Exec(t.Context(), `insert into role_assignments (tenant_id, element_id, role_id, member_id)
			select $1, $2, id, $3 from roles where tenant_id = $1 and key = $4`, c.tenantID, c.ids[key], c.team.member, role); err != nil {
			t.Fatal(err)
		}
	}
	notices := func() map[string]map[string]any {
		t.Helper()
		out := map[string]map[string]any{}
		for _, it := range asList(c.team.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
			n := asObj(it)
			if p := asObj(n["payload"]); p["campaign"] == "Campagna 2098" && p["asked_cents"] != nil {
				out[n["element_key"].(string)] = p
			}
		}
		return out
	}
	if n := notices(); len(n) != 0 {
		t.Fatalf("a campagna aperta gli importi sono ancora proposte: %v", n)
	}
	c.admin.do("POST", c.camp+"/close", map[string]any{"note": "La seduta è finita prima"}, http.StatusOK)
	n := notices()
	if len(n) != 2 {
		t.Fatalf("un avviso per richiesta, e solo sulle proprie: %v", n)
	}
	if p := n[c.written]; p["event"] != "campaign_won" || i64(p["amount_cents"]) != 15_000_000 || i64(p["asked_cents"]) != 20_000_000 || p["note"] != "Le notifiche personalizzate" {
		t.Fatalf("chi ha ottenuto meno: %v", p)
	}
	if p := n[c.left]; p["event"] != "campaign_left_out" || p["note"] != "Il beneficio non è misurato" {
		t.Fatalf("chi è rimasto fuori: %v", p)
	}
	page := asObj(c.team.do("GET", "/api/v1/portal/requests/"+c.written, nil, http.StatusOK)["campaign"])
	if page["won"] != true || i64(page["amount_cents"]) != 15_000_000 || i64(page["asked_cents"]) != 20_000_000 || page["note"] != "Le notifiche personalizzate" {
		t.Fatalf("lo stesso nella pagina del portale: %v", page)
	}
}
