//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// Prima di sospendere una persona si vede anche il lavoro aperto assegnato a lei (attività, condizioni, vulnerabilità,
// test, richieste di audit) e si passa a un'altra; ciò che quella non può ricevere resta nell'elenco con il motivo,
// senza fermare il resto. Il lavoro chiuso non compare.
func TestHandoverIncludesOpenWork(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	dept := e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto incassi", "kind": "department"}, http.StatusCreated)["id"].(string)
	space, open := teamStory(t, e, "Incassi", dept, "Riconciliazione")
	story := func(title string) string {
		return e.admin.do("POST", "/api/v1/work/spaces/"+space+"/items", map[string]any{"type": "story", "title": title}, http.StatusCreated)["key"].(string)
	}
	secret, closed := story("Accordo riservato"), story("Già fatta")
	leaving, next := unitMember(t, e, "uscente"), unitMember(t, e, "subentrante")
	for _, k := range []string{open, secret, closed} {
		e.admin.do("PUT", "/api/v1/work/elements/"+k+"/assignee", map[string]any{"member_id": leaving.member}, http.StatusOK)
	}
	e.admin.do("PUT", "/api/v1/elements/"+elementID(t, e.admin, secret)+"/confidential", map[string]any{"on": true, "members": []string{leaving.member}}, http.StatusOK)
	id := elementID(t, e.admin, open)
	one := func(sql string, args ...any) (out string) {
		t.Helper()
		if err := testDB.Owner.QueryRow(ctx, sql, args...).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	spExec(t, `update elements e set state_id = (select o.id from options o join options cur on cur.id = e.state_id
		where o.option_set_id = cur.option_set_id and o.category = 'done' limit 1) where e.id = $1`, elementID(t, e.admin, closed))
	req := one(`insert into approval_requests (tenant_id, element_id, stage, subject, status) values ($1, $2, 'Prova', 'phase_gate', 'approved') returning id::text`, e.tenantID, id)
	step := one(`insert into approval_steps (tenant_id, request_id, ordinal, approver_member_id, decision, decided_at) values ($1, $2, 1, $3, 'approved', now()) returning id::text`,
		e.tenantID, req, e.admin.member)
	spExec(t, `insert into approval_conditions (tenant_id, request_id, step_id, ordinal, text, owner_id) values ($1, $2, $3, 1, 'Piano di rientro', $4)`,
		e.tenantID, req, step, leaving.member)
	spExec(t, `insert into findings (tenant_id, fingerprint, source, severity, cve, assignee_id, stage) values ($1, 'f1', 'prova', 'high', 'CVE-2026-1', $2, 'taken')`,
		e.tenantID, leaving.member)
	cycle := one(`insert into test_sets (tenant_id, id, origin, source_key, name, status) values ($1, gen_random_uuid(), 'native', 'c1', 'Collaudo', 'open') returning id::text`, e.tenantID)
	spExec(t, `insert into test_set_items (tenant_id, id, test_set_id, source_key, test_name, status, assignee_id)
		values ($1, gen_random_uuid(), $2, 'i1', 'Login', 'no_run', $3), ($1, gen_random_uuid(), $2, 'i2', 'Logout', 'passed', $3)`, e.tenantID, cycle, leaving.member)

	path := "/api/v1/admin/members/" + leaving.member + "/handover"
	count := func() map[string]int {
		n := map[string]int{}
		for _, it := range cList(e.admin.do("GET", path, nil, http.StatusOK)["items"]) {
			n[cObj(it)["kind"].(string)]++
		}
		return n
	}
	if n := count(); n["work"] != 2 || n["condition"] != 1 || n["finding"] != 1 || n["test"] != 1 {
		t.Fatalf("il lavoro aperto della persona non è tutto nell'elenco: %v", n)
	}
	res := e.admin.do("POST", path, map[string]any{"to": next.member, "reason": "Lascia l'azienda"}, http.StatusOK)
	moved, left := cObj(res["moved"]), cList(res["left"])
	if moved["work"] != float64(1) || moved["condition"] != float64(1) || moved["finding"] != float64(1) || moved["test"] != float64(1) {
		t.Fatalf("passato alla persona nuova: %v", moved)
	}
	if len(left) != 1 || cObj(left[0])["code"] != "validation.assignee_cannot_read" {
		t.Fatalf("ciò che non può ricevere resta con il motivo: %v", left)
	}
	if n := count(); len(n) != 1 || n["work"] != 1 {
		t.Fatalf("dopo il passaggio resta solo l'elemento riservato: %v", n)
	}
	if who := one(`select assignee_id::text from elements where id = $1`, id); who != next.member {
		t.Fatalf("la story aperta è di %s", who)
	}
}
