//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/demand"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// La campagna di demand per esercizio: il censimento fino al plafond con la linea, il budget
// approvato al posto della stima, le scadenze per gruppo con i solleciti, la richiesta del portale che entra nella
// campagna con il gruppo precompilato, il workshop e la chiusura con la baseline immutabile.

type campEnv struct {
	e                *sgEnv
	admin, dm, req   *user
	fy               string
	alfa, beta       string // identificativi delle opzioni del campo del gruppo
	keys             map[string]string
	ids              map[string]string
	camp             string
	svc              *demand.Campaigns
	exec             func(q string, args ...any)
	today, yesterday string
}

func newCampEnv(t *testing.T) *campEnv {
	e := newSGEnv(t, "camp")
	c := &campEnv{e: e, keys: map[string]string{}, ids: map[string]string{}}
	c.admin = login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	c.dm = e.member("demandmanager", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	c.req = e.member("richiedente", tenant.MemberInput{Roles: []string{"requester"}})
	c.svc = demand.NewCampaigns(nil, nil, nil)
	now := time.Now().UTC()
	c.today, c.yesterday = now.Format("2006-01-02"), now.AddDate(0, 0, -1).Format("2006-01-02")
	c.exec = func(q string, args ...any) {
		t.Helper()
		if _, err := testDB.Owner.Exec(context.Background(), q, append([]any{e.tenantID}, args...)...); err != nil {
			t.Fatalf("%v: %s", err, q)
		}
	}
	// Il campo del gruppo, a scelta tra due programmi.
	f := c.admin.do("POST", "/api/v1/fields", map[string]any{"key": "programma_demand", "name": "Programma", "data_type": "enum",
		"options": []map[string]any{{"name": "Alfa"}, {"name": "Beta"}}}, http.StatusCreated)
	for _, o := range f["options"].([]any) {
		m := o.(map[string]any)
		if m["name"] == "Alfa" {
			c.alfa = m["id"].(string)
		} else {
			c.beta = m["id"].(string)
		}
	}
	c.admin.do("PUT", "/api/v1/fields/programma_demand/types/business_request", map[string]any{}, http.StatusOK)
	// L'esercizio 2027 con un plafond da 1.000 € (100.000 centesimi).
	if err := testDB.Owner.QueryRow(context.Background(), `insert into fiscal_years (tenant_id, name, start_date, end_date, envelope_cents)
		values ($1, '2027', '2027-01-01', '2027-12-31', 100000) returning id::text`, e.tenantID).Scan(&c.fy); err != nil {
		t.Fatal(err)
	}
	return c
}

// request crea una richiesta (fuori dalla Bozza, così entra in graduatoria) con stima e programma.
func (c *campEnv) request(name, group string, estimate int64) {
	body := map[string]any{"title": name, "fields": map[string]any{"programma_demand": group}}
	if estimate > 0 {
		body["estimate_low_cents"], body["estimate_high_cents"] = estimate, estimate
	}
	r := c.dm.do("POST", "/api/v1/demand/requests", body, http.StatusCreated)
	c.dm.do("POST", "/api/v1/elements/"+r["id"].(string)+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	c.keys[name], c.ids[name] = r["key"].(string), r["id"].(string)
}

func (c *campEnv) census() map[string]any {
	return c.admin.do("GET", "/api/v1/demand/campaigns/"+c.camp+"/census", nil, http.StatusOK)
}

func campItem(cen map[string]any, key string) map[string]any {
	for _, it := range cen["items"].([]any) {
		if m := it.(map[string]any); m["key"] == key {
			return m
		}
	}
	return nil
}

func TestCensusCampaignAndDeadlines(t *testing.T) {
	c := newCampEnv(t)
	ctx := context.Background()
	// Cinque richieste da 300 € in ordine (4 con stima, 2 senza), poi il censimento.
	c.request("Uno", c.alfa, 30000)
	c.request("Due", c.alfa, 30000)
	c.request("Tre", c.beta, 30000)
	c.request("Quattro", c.beta, 30000)
	c.request("Cinque senza stima", c.alfa, 0)
	c.request("Sei senza stima", c.beta, 0)

	// Chi non governa il portafoglio non crea campagne.
	c.req.do("POST", "/api/v1/demand/campaigns", map[string]any{"fiscal_year_id": c.fy, "title": "x"}, http.StatusForbidden)
	cp := c.admin.do("POST", "/api/v1/demand/campaigns", map[string]any{"fiscal_year_id": c.fy, "title": "Campagna 2027",
		"group_field": "programma_demand"}, http.StatusCreated)
	c.camp = cp["id"].(string)
	if cp["status"] != "draft" || len(cp["phases"].([]any)) != 4 || i64(cp["envelope_cents"]) != 100000 {
		t.Fatalf("campagna creata: %v", cp)
	}
	// Una sola campagna per esercizio.
	c.admin.do("POST", "/api/v1/demand/campaigns", map[string]any{"fiscal_year_id": c.fy, "title": "Doppia"}, http.StatusUnprocessableEntity)
	// Le richieste dell'esercizio senza campagna si portano dentro.
	if n := len(c.admin.do("GET", "/api/v1/demand/campaigns/"+c.camp+"/candidates", nil, http.StatusOK)["items"].([]any)); n != 6 {
		t.Fatalf("candidate: %d", n)
	}
	if got := c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/candidates", map[string]any{"all": true}, http.StatusOK); i64(got["added"]) != 6 {
		t.Fatalf("aggiunte: %v", got)
	}

	// Plafond 1000, richieste da 300: le prime tre dentro, la quarta oltre la linea, le senza stima dopo (contano zero).
	cen := c.census()
	if i64(cen["envelope_cents"]) != 100000 || i64(cen["inside_cents"]) != 90000 || i64(cen["total_cents"]) != 120000 ||
		i64(cen["remaining_cents"]) != 10000 || i64(cen["inside_count"]) != 3 || i64(cen["over_count"]) != 3 || i64(cen["without_estimate"]) != 2 {
		t.Fatalf("censimento: %v", cen)
	}
	for k, want := range map[string]bool{"Uno": true, "Due": true, "Tre": true, "Quattro": false, "Cinque senza stima": false} {
		if it := campItem(cen, c.keys[k]); it == nil || it["inside"] != want {
			t.Fatalf("%s: dentro=%v atteso %v (%v)", k, it["inside"], want, it)
		}
	}
	if it := campItem(cen, c.keys["Tre"]); i64(it["position"]) != 3 || i64(it["cumulative_cents"]) != 90000 || it["amount_source"] != "estimate_high" {
		t.Fatalf("terza richiesta: %v", it)
	}
	if g := cen["groups"].([]any); len(g) != 2 || g[0].(map[string]any)["label"] != "Alfa" || i64(g[0].(map[string]any)["count"]) != 3 {
		t.Fatalf("gruppi: %v", cen["groups"])
	}

	// Un budget approvato conta al posto della stima: la richiesta «Uno» pesa 100 € e la quarta rientra nel plafond.
	var cat, bud string
	if err := testDB.Owner.QueryRow(ctx, `insert into cost_categories (tenant_id, name, nature) values ($1, 'Consulenza', 'opex') returning id::text`, c.e.tenantID).Scan(&cat); err != nil {
		t.Fatal(err)
	}
	if err := testDB.Owner.QueryRow(ctx, `insert into budgets (tenant_id, element_id, fiscal_year_id, kind, status) values ($1, $2, $3, 'approved', 'approved') returning id::text`,
		c.e.tenantID, c.ids["Uno"], c.fy).Scan(&bud); err != nil {
		t.Fatal(err)
	}
	c.exec(`insert into budget_lines (tenant_id, budget_id, cost_category_id, amount_cents) values ($1, $2, $3, 10000)`, bud, cat)
	cen = c.census()
	if it := campItem(cen, c.keys["Uno"]); i64(it["amount_cents"]) != 10000 || it["amount_source"] != "approved_budget" {
		t.Fatalf("budget approvato: %v", it)
	}
	if it := campItem(cen, c.keys["Quattro"]); it["inside"] != true || i64(cen["inside_cents"]) != 100000 || i64(cen["remaining_cents"]) != 0 {
		t.Fatalf("con il budget la quarta rientra: %v %v", it, cen)
	}

	// Scadenze per gruppo: Alfa tra 7 giorni (Cinque è senza stima), Beta ieri (Sei è senza stima: in ritardo).
	in7 := time.Now().UTC().AddDate(0, 0, 7).Format("2006-01-02")
	c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/deadlines", map[string]any{"phase_key": "estimate", "group_value": c.alfa, "due_on": in7}, http.StatusOK)
	// Il gruppo si può dare anche col nome dell'opzione: diventa l'id, come nelle richieste (la stessa scadenza di Beta).
	late := c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/deadlines", map[string]any{"phase_key": "estimate", "group_value": "beta", "due_on": c.yesterday}, http.StatusOK)
	if late["group_value"] != c.beta {
		t.Fatalf("gruppo dal nome dell'opzione: %v", late["group_value"])
	}
	if late["status"] != "late" || i64(late["incomplete"]) != 1 || i64(late["days_late"]) != 1 || late["group_label"] != "Beta" {
		t.Fatalf("scadenza superata: %v", late)
	}
	c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/deadlines", map[string]any{"phase_key": "inventata", "due_on": in7}, http.StatusUnprocessableEntity)
	// Le scadenze seguono la fase quando cambia chiave (come nelle migrazioni che rinominano i codici).
	var moved int
	if err := testDB.Owner.QueryRow(ctx, `with p as (update demand_campaign_phases set key = 'estimate_renamed' where campaign_id = $1 and key = 'estimate' returning 1)
		select count(*) from p`, c.camp).Scan(&moved); err != nil || moved != 1 {
		t.Fatalf("fase con scadenze rinominata: %d %v", moved, err)
	}
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from demand_campaign_deadlines where campaign_id = $1 and phase_key = 'estimate_renamed'`, c.camp).Scan(&moved); err != nil || moved != 2 {
		t.Fatalf("scadenze dietro alla fase: %d %v", moved, err)
	}
	if _, err := testDB.Owner.Exec(ctx, `update demand_campaign_phases set key = 'estimate' where campaign_id = $1 and key = 'estimate_renamed'`, c.camp); err != nil {
		t.Fatal(err)
	}
	if ov := c.census()["overdue"].([]any); len(ov) != 1 || ov[0].(map[string]any)["group_label"] != "Beta" {
		t.Fatalf("scadenze superate: %v", ov)
	}

	// Inviti: la persona del portale rappresenta Alfa. In bozza nessun avviso; all'apertura ne parte uno.
	c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/invites", map[string]any{"member_id": c.req.member, "group_value": c.alfa}, http.StatusCreated)
	notices := func(event string) int {
		var n int
		if err := testDB.Owner.QueryRow(ctx, `select count(*) from notifications where tenant_id = $1 and member_id = $2 and kind = 'project' and payload->>'event' = $3`,
			c.e.tenantID, c.req.member, event).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if notices("campaign_open") != 0 {
		t.Fatal("niente avviso prima dell'apertura")
	}
	c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/open", nil, http.StatusOK)
	c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/open", nil, http.StatusUnprocessableEntity)
	if notices("campaign_open") != 1 {
		t.Fatalf("avvisi all'apertura: %d", notices("campaign_open"))
	}

	// Solleciti: 7 giorni prima parte uno solo anche ripetendo il controllo; a un giorno ne parte un altro.
	run := func(today string) int {
		var n int
		if err := testDB.InTenant(ctx, c.e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			var err error
			n, err = c.svc.CheckRemindersTenant(ctx, tx, today)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := run(c.today); n != 1 {
		t.Fatalf("primo giro: %d", n)
	}
	if n := run(c.today); n != 0 {
		t.Fatalf("sollecito non idempotente: %d", n)
	}
	if notices("campaign_reminder") != 1 {
		t.Fatalf("avvisi al referente: %d", notices("campaign_reminder"))
	}
	if n := run(time.Now().UTC().AddDate(0, 0, 6).Format("2006-01-02")); n != 1 { // a un giorno dalla scadenza
		t.Fatalf("giro a un giorno: %d", n)
	}
	if n := run(time.Now().UTC().AddDate(0, 0, 6).Format("2006-01-02")); n != 0 {
		t.Fatalf("giro a un giorno ripetuto: %d", n)
	}

	// La fascia del portale: fase corrente e scadenza del gruppo della persona.
	strip := c.req.do("GET", "/api/v1/demand/campaigns/current", nil, http.StatusOK)["campaign"].(map[string]any)
	if strip["title"] != "Campagna 2027" || strip["group_label"] != "Alfa" || strip["deadline"].(map[string]any)["due_on"] != in7 ||
		strip["phase"].(map[string]any)["key"] != "collect" {
		t.Fatalf("fascia del portale: %v", strip)
	}
	// Il richiedente non legge la campagna né il censimento.
	c.req.do("GET", "/api/v1/demand/campaigns/"+c.camp+"/census", nil, http.StatusForbidden)

	// Una richiesta nata dal portale con la campagna aperta entra nella campagna, con il gruppo precompilato.
	dr := c.req.do("POST", "/api/v1/portal/drafts", map[string]any{"type": "business_request", "title": "Dal portale",
		"data": map[string]any{"description": "Serve un cruscotto per il programma."}}, http.StatusCreated)
	el := c.req.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
	var inCamp, grp *string
	if err := testDB.Owner.QueryRow(ctx, `select d.campaign_id::text, e.fields->>'programma_demand' from ext_demand d join elements e on e.id = d.element_id where d.element_id = $1`,
		el["id"]).Scan(&inCamp, &grp); err != nil || inCamp == nil || *inCamp != c.camp || grp == nil || *grp != c.alfa {
		t.Fatalf("richiesta del portale: campagna=%v gruppo=%v %v", inCamp, grp, err)
	}

	// Workshop: le richieste di Alfa all'ordine del giorno di una seduta, con lo scopo «informazione».
	body := c.admin.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"].([]any)[0].(map[string]any)
	mt := c.admin.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": body["id"], "scheduled_at": time.Now().UTC().AddDate(0, 0, 10).Format(time.RFC3339)}, http.StatusCreated)
	ws := c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/workshop", map[string]any{"meeting_id": mt["id"], "group_value": c.alfa}, http.StatusOK)
	if len(ws["added"].([]any)) != 4 { // Uno, Due, Cinque e quella del portale
		t.Fatalf("workshop: %v", ws)
	}
	var purposes int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from meeting_items where meeting_id = $1 and purpose = 'information'`, mt["id"]).Scan(&purposes); err != nil || purposes != 4 {
		t.Fatalf("punti dell'ordine del giorno: %d %v", purposes, err)
	}
	if ws = c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/workshop", map[string]any{"meeting_id": mt["id"], "group_value": c.alfa}, http.StatusOK); len(ws["added"].([]any)) != 0 || len(ws["already"].([]any)) != 4 {
		t.Fatalf("workshop ripetuto: %v", ws)
	}
}

func TestCampaignClosureAndBaseline(t *testing.T) {
	c := newCampEnv(t)
	ctx := context.Background()
	for i, n := range []string{"Uno", "Due", "Tre", "Quattro"} {
		g := c.alfa
		if i%2 == 1 {
			g = c.beta
		}
		c.request(n, g, 30000)
	}
	cp := c.admin.do("POST", "/api/v1/demand/campaigns", map[string]any{"fiscal_year_id": c.fy, "title": "Campagna 2027", "group_field": "programma_demand"}, http.StatusCreated)
	c.camp = cp["id"].(string)
	c.admin.do("POST", "/api/v1/demand/campaigns/"+c.camp+"/candidates", map[string]any{"all": true}, http.StatusOK)
	base := "/api/v1/demand/campaigns/" + c.camp
	// Non si chiude una campagna in bozza, né un amministratore di portafoglio prima del consolidamento.
	c.admin.do("POST", base+"/close", map[string]any{}, http.StatusUnprocessableEntity)
	c.admin.do("POST", base+"/open", nil, http.StatusOK)
	pm := c.e.member("portfoliomanager", tenant.MemberInput{Roles: []string{"portfolio_manager"}})
	if r := pm.doRaw("POST", base+"/close", map[string]any{}); r.status != http.StatusUnprocessableEntity {
		t.Fatalf("chiusura anticipata: %d %s", r.status, r.body)
	}
	// Le fasi si spostano: il consolidamento è cominciato.
	phases := []map[string]any{
		{"key": "collect", "label": "Raccolta idee", "starts_on": "2026-01-01", "ends_on": "2026-01-31"},
		{"key": "refine", "label": "Messa a punto", "starts_on": "2026-02-01", "ends_on": "2026-02-28"},
		{"key": "estimate", "label": "Stime e pianificazione", "starts_on": "2026-03-01", "ends_on": "2026-03-31"},
		{"key": "consolidate", "label": "Consolidamento", "starts_on": c.yesterday, "ends_on": time.Now().UTC().AddDate(0, 0, 20).Format("2006-01-02")},
	}
	up := pm.do("PATCH", base, map[string]any{"phases": phases}, http.StatusOK)
	if cur := up["current_phase"].(map[string]any); cur["key"] != "consolidate" || cur["label"] != "Consolidamento" {
		t.Fatalf("fase corrente: %v", up["current_phase"])
	}

	// Chiusura: la baseline è la fotografia del censimento (3 dentro, 1 oltre) e le richieste non si spostano.
	res := pm.do("POST", base+"/close", map[string]any{"note": "Baseline 2027"}, http.StatusOK)
	b1 := res["baseline"].(map[string]any)
	if res["campaign"].(map[string]any)["status"] != "closed" || i64(b1["items"]) != 4 || i64(b1["inside_items"]) != 3 || i64(b1["total_cents"]) != 120000 || i64(b1["inside_cents"]) != 90000 {
		t.Fatalf("chiusura: %v", res)
	}
	if st := state(t, c.dm, c.keys["Quattro"]); st != "Inviata" {
		t.Fatalf("la chiusura non sposta le richieste: %s", st)
	}
	// Una campagna chiusa non si riapre né si modifica.
	pm.do("POST", base+"/open", nil, http.StatusUnprocessableEntity)
	pm.do("PATCH", base, map[string]any{"title": "Altro"}, http.StatusUnprocessableEntity)
	pm.do("POST", base+"/close", map[string]any{}, http.StatusUnprocessableEntity)

	// La baseline è immutabile: né le righe né la testata si aggiornano.
	if _, err := testDB.Owner.Exec(ctx, `update portfolio_baseline_items set amount_cents = 1 where baseline_id = $1`, b1["id"]); err == nil {
		t.Fatal("le righe della baseline si sono lasciate modificare")
	}
	if _, err := testDB.Owner.Exec(ctx, `update portfolio_baselines set note = 'x' where id = $1`, b1["id"]); err == nil {
		t.Fatal("la testata della baseline si è lasciata modificare")
	}
	// Una seconda baseline, con una richiesta cambiata nel frattempo, non tocca la prima.
	c.exec(`update ext_demand set estimate_high_cents = 60000, estimate_low_cents = 60000 where tenant_id = $1 and element_id = $2`, c.ids["Uno"])
	b2 := pm.do("POST", base+"/baseline", map[string]any{"note": "Dopo la revisione"}, http.StatusCreated)
	if b2["id"] == b1["id"] || i64(b2["total_cents"]) != 150000 || i64(b2["inside_items"]) != 2 {
		t.Fatalf("seconda baseline: %v", b2)
	}
	list := pm.do("GET", base+"/baselines", nil, http.StatusOK)["items"].([]any)
	if len(list) != 2 {
		t.Fatalf("baseline: %v", list)
	}
	d1 := pm.do("GET", base+"/baselines/"+b1["id"].(string), nil, http.StatusOK)
	if i64(d1["total_cents"]) != 120000 || len(d1["rows"].([]any)) != 4 || i64(d1["rows"].([]any)[0].(map[string]any)["amount_cents"]) != 30000 {
		t.Fatalf("la prima baseline è cambiata: %v", d1)
	}
	if n := c.auditN(t, "demand.campaign.close"); n != 1 {
		t.Fatalf("registro della chiusura: %d", n)
	}
}

func (c *campEnv) auditN(t *testing.T, action string) int {
	var n int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from audit_log where tenant_id = $1 and action = $2`, c.e.tenantID, action).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
