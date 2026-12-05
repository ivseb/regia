package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"regia/internal/modules/finance"
	"regia/internal/platform/tenant"
)

// Simulazione Voltaria (F40/F38/F50, F24): chi decide in seduta vede le decisioni dei passi precedenti con le
// condizioni, il totale del budget in decisione (non la stima) e gli avvisi di conflitto d'interesse; la decisione
// registrata dopo la conferma lo lascia scritto nell'audit e il verbale lo elenca.
func TestSeduteContestoDelPunto(t *testing.T) {
	c := newComitatiEnv(t, "sedctx")
	ctx := context.Background()
	if err := tenant.Provision(ctx, testDB, c.e.slug, []tenant.Provisioner{finance.Provision}); err != nil {
		t.Fatal(err)
	}
	fin := c.e.member("finanza", tenant.MemberInput{Roles: []string{"editor", "finance"}})
	// Lo sponsor siede anche nel comitato.
	c.admin.do("PATCH", "/api/v1/governance/bodies/"+c.bodyID, map[string]any{"name": "Comitato investimenti", "kind": "investment_committee",
		"chair_id": c.chair, "secretary_id": c.seg.member, "quorum": 1,
		"members": []any{map[string]any{"member_id": c.mem.member}, map[string]any{"member_id": c.spo.member}, map[string]any{"member_id": c.seg.member, "voting": false}}}, http.StatusOK)

	r := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Piattaforma casse", "sponsor_id": c.spo.member,
		"estimate_low_cents": 10_000_000, "estimate_high_cents": 20_000_000}, http.StatusCreated)
	id, key := r["id"].(string), r["key"].(string)
	c.dm.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)

	fy := fin.do("POST", "/api/v1/finance/fiscal-years", map[string]any{"name": "2026", "start_date": "2026-01-01", "end_date": "2026-12-31"}, http.StatusCreated)["id"].(string)
	cats := map[string]string{}
	for _, cat := range fin.do("GET", "/api/v1/finance/overview", nil, http.StatusOK)["categories"].([]any) {
		m := cat.(map[string]any)
		cats[m["code"].(string)] = m["id"].(string)
	}
	// 300.000 €: oltre la soglia dei 250.000, passa da sponsor, PMO e comitato.
	b := fin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": fy,
		"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 30_000_000}}}, http.StatusCreated)
	fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	steps := c.steps(key)
	if len(steps) != 3 {
		t.Fatalf("passi del budget: %v", steps)
	}
	c.spo.do("POST", "/api/v1/approvals/steps/"+c.obj(steps[0])["id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": "Serve alla filiale"}, http.StatusNoContent)
	c.pmo.do("POST", "/api/v1/approvals/steps/"+c.obj(steps[1])["id"].(string)+"/decision",
		map[string]any{"decision": "approved_with_conditions", "comment": "Costi da rivedere", "conditions": "Ridurre la consulenza del 10%"}, http.StatusNoContent)

	mid := c.heldMeeting(t, "2027-03-02T15:00:00+01:00")
	path := "/api/v1/governance/meetings/" + mid
	m := c.seg.do("GET", path, nil, http.StatusOK)
	var item map[string]any
	for _, it := range c.list(m["items"]) {
		if c.obj(it)["key"] == key {
			item = c.obj(it)
		}
	}
	if item == nil {
		t.Fatalf("il budget non è all'ordine del giorno: %v", m["items"])
	}
	prior := c.list(item["prior_decisions"])
	if len(prior) != 2 {
		t.Fatalf("decisioni dei passi precedenti: %v", prior)
	}
	if p := c.obj(prior[0]); p["outcome"] != "approved" || p["note"] != "Serve alla filiale" || p["decided_by"] != "sponsor" {
		t.Fatalf("prima decisione: %v", p)
	}
	if p := c.obj(prior[1]); p["outcome"] != "approved_with_conditions" || !strings.Contains(p["conditions"].(string), "consulenza") || p["decided_by"] != "pmo" {
		t.Fatalf("seconda decisione: %v", p)
	}
	bud := c.obj(item["budget"])
	if i64(bud["total_cents"]) != 30_000_000 || i64(item["amount_cents"]) != 30_000_000 || bud["has_node"] != false || bud["numbers_known"] != false {
		t.Fatalf("budget in decisione: %v (importo %v)", bud, item["amount_cents"])
	}
	cf := c.list(item["conflicts"])
	if len(cf) != 1 || c.obj(cf[0])["name"] != "sponsor" || c.obj(cf[0])["role"] != "sponsor" {
		t.Fatalf("avvisi di conflitto: %v", item["conflicts"])
	}
	if d := m["minutes_draft"].(string); !strings.Contains(d, "Avviso di conflitto d'interesse: sponsor è sponsor di questa richiesta") || !strings.Contains(d, "(300 k€)") {
		t.Fatalf("bozza del verbale:\n%s", d)
	}

	// La decisione non è bloccata dall'avviso; con la conferma, l'audit la ricorda.
	c.seg.do("POST", path+"/items/"+key+"/decision", map[string]any{"decision": "approved", "note": "ok", "conflict_confirmed": true}, http.StatusOK)
	var n int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'governance.meeting.decision'
		and payload->>'conflict_confirmed' = 'true' and jsonb_array_length(payload->'conflicts') = 1`, c.e.tenantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit con i conflitti: %d %v", n, err)
	}
}

// F83: il Registro di audit si esporta in CSV con gli stessi filtri e permessi della lista.
func TestRegistroAuditEsportaCSV(t *testing.T) {
	c := newComitatiEnv(t, "auexp")
	code, h, body := c.admin.get("/api/v1/audit/export")
	if code != http.StatusOK || !strings.HasPrefix(h.Get("Content-Type"), "text/csv") || !strings.Contains(string(body), "seq,data,azione,tipo_oggetto") || !strings.Contains(string(body), "chiave_oggetto,titolo_oggetto") {
		t.Fatalf("esportazione: %d %s\n%s", code, h.Get("Content-Type"), body)
	}
	all := strings.Count(string(body), "\n")
	_, _, only := c.admin.get("/api/v1/audit/export?action=governance.body.update")
	n := strings.Count(string(only), "\n")
	if n < 2 || n >= all || !strings.Contains(string(only), "governance.body.update") {
		t.Fatalf("il filtro per azione non vale nell'esportazione: %d righe su %d\n%s", n, all, only)
	}
	if code, _, _ := c.spo.get("/api/v1/audit/export"); code != http.StatusForbidden {
		t.Fatalf("senza audit.read l'esportazione non è consentita: %d", code)
	}
}
