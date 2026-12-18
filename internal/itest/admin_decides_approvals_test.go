//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
)

// L'amministratore può decidere anche ciò che ha chiesto lui, e lo trova: in «Da fare», nell'elenco delle approvazioni
// e nella scheda. Nacque dal budget di una richiesta: il server lo lasciava approvare, ma l'approvazione spariva da
// ogni elenco e la pagina non diceva come.

// withReason è do con la motivazione d'ufficio nell'intestazione, come fa il client dopo averla chiesta.
func (u *user) withReason(method, path string, body any, reason string, want int) {
	u.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, u.base+path, strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Regia-Reason", reason)
	resp, err := u.c.Do(req)
	if err != nil {
		u.t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		u.t.Fatalf("%s %s: %d, atteso %d", method, path, resp.StatusCode, want)
	}
}

// entriesOf sono le voci di una chiave in un elenco di «Da fare» (decisions, waiting) o nelle approvazioni da decidere.
func entriesOf(items any, field, key string) (out []map[string]any) {
	list, _ := items.([]any)
	for _, x := range list {
		if m := x.(map[string]any); m[field] == key {
			out = append(out, m)
		}
	}
	return out
}

// budgetSubmitted crea e invia da u il budget di una richiesta nuova, con lo sponsor indicato; restituisce la chiave, il
// budget e il passo in attesa come lo vede u.
func (e *budgetEnv) budgetSubmitted(u *user, titolo, sponsor string) (key, budget string) {
	e.t.Helper()
	r := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": titolo, "sponsor_id": sponsor}, http.StatusCreated)
	key = r["key"].(string)
	b := u.do("POST", "/api/v1/finance/budgets", map[string]any{"element": key, "fiscal_year_id": e.fy,
		"lines": []map[string]any{{"cost_category_id": e.categories()["CONS"], "amount_cents": 1_000_000}}}, http.StatusCreated)
	budget = b["id"].(string)
	u.do("POST", "/api/v1/finance/budgets/"+budget+"/submit", nil, http.StatusOK)
	return key, budget
}

func passoAttivo(t *testing.T, u *user, key string) map[string]any {
	t.Helper()
	for _, a := range u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"].([]any) {
		for _, s := range a.(map[string]any)["steps"].([]any) {
			if m := s.(map[string]any); m["decision"] == "pending" && (m["can_decide"] == true || m["not_you"] != nil) {
				return m
			}
		}
	}
	t.Fatalf("nessun passo attivo su %s", key)
	return nil
}

func TestAdminApprovesOwnBudget(t *testing.T) {
	e := newBudgetEnv(t, "bamm")
	e.baseTree()
	todo := func(u *user) map[string]any { return u.do("GET", "/api/v1/todo", nil, http.StatusOK) }
	stato := func(id string) string {
		return e.fin.do("GET", "/api/v1/finance/budgets/"+id, nil, http.StatusOK)["status"].(string)
	}
	byAdmin := func(step string) (v string) {
		if err := e.d.Owner.QueryRow(context.Background(), `select coalesce(payload->>'by_admin', '') from audit_log
			where tenant_id = $1 and action = 'approval.decision' and entity_id = $2`, e.tenantID, step).Scan(&v); err != nil {
			t.Fatal(err)
		}
		return v
	}

	// Ha chiesto lui ed è lui lo sponsor, unico a decidere: lo trova tra le decisioni e lo approva, dicendo perché.
	key, id := e.budgetSubmitted(e.admin, "Chiesto e deciso da me", e.admin.member)
	s := passoAttivo(t, e.admin, key)
	if s["can_decide"] != true || s["by_admin"] != true || s["not_you"] != "requested" {
		t.Fatalf("la scheda offre la decisione d'ufficio: %v", s)
	}
	td := todo(e.admin)
	if d := entriesOf(td["decisions"], "element_key", key); len(d) != 1 || d[0]["by_admin"] != true || d[0]["step_id"] != s["id"] {
		t.Fatalf("tra le decisioni da prendere: %v", d)
	}
	if w := entriesOf(td["waiting"], "key", key); len(w) != 0 {
		t.Fatalf("non è in attesa di altri: %v", w)
	}
	if d := entriesOf(e.admin.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"], "element_key", key); len(d) != 1 || d[0]["by_admin"] != true {
		t.Fatalf("tra le approvazioni da decidere: %v", d)
	}
	path := "/api/v1/approvals/steps/" + s["id"].(string) + "/decision"
	if r := e.admin.do("POST", path, map[string]any{"decision": "approved"}, http.StatusUnprocessableEntity); r["code"] != "validation.by_admin_reason" {
		t.Fatalf("la motivazione la chiede il dialogo unico: %v", r)
	}
	e.admin.withReason("POST", path, map[string]any{"decision": "approved"}, "concordato in direzione", http.StatusNoContent)
	if stato(id) != "approved" || byAdmin(s["id"].(string)) != "true" {
		t.Fatalf("approvato d'ufficio: %s, by_admin %q", stato(id), byAdmin(s["id"].(string)))
	}

	// Ha chiesto lui e decide un altro: sta in attesa di altri, ma la scheda gli dà il comando.
	key, id = e.budgetSubmitted(e.admin, "Chiesto da me, decide lo sponsor", e.sponsor.member)
	s = passoAttivo(t, e.admin, key)
	if s["by_admin"] != true || s["not_you"] != nil {
		t.Fatalf("passo di un altro: %v", s)
	}
	if td = todo(e.admin); len(entriesOf(td["waiting"], "key", key)) != 1 || len(entriesOf(td["decisions"], "element_key", key)) != 0 {
		t.Fatalf("in attesa di altri: %v", td["waiting"])
	}
	e.admin.withReason("POST", "/api/v1/approvals/steps/"+s["id"].(string)+"/decision", map[string]any{"decision": "approved"}, "lo sponsor è assente", http.StatusNoContent)
	if stato(id) != "approved" {
		t.Fatalf("approvato al posto dello sponsor: %s", stato(id))
	}

	// L'ha preparato lui ma l'ha inviato un altro: chi prepara non decide, l'amministratore sì.
	r := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Preparato da me", "sponsor_id": e.admin.member}, http.StatusCreated)
	b := e.admin.do("POST", "/api/v1/finance/budgets", map[string]any{"element": r["key"], "fiscal_year_id": e.fy,
		"lines": []map[string]any{{"cost_category_id": e.categories()["CONS"], "amount_cents": 1_000_000}}}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/finance/budgets/"+b["id"].(string)+"/submit", nil, http.StatusOK)
	if d := entriesOf(todo(e.admin)["decisions"], "element_key", r["key"].(string)); len(d) != 1 || d[0]["by_admin"] != true {
		t.Fatalf("preparato da me: %v", d)
	}

	// Chi non amministra resta escluso dalla sua richiesta, e la legge in attesa di altri (prima spariva).
	key, id = e.budgetSubmitted(e.fin, "Chiesto dalla finanza", e.fin.member)
	s = passoAttivo(t, e.fin, key)
	if s["can_decide"] == true || s["by_admin"] == true || s["not_you"] != "requested" {
		t.Fatalf("chi ha chiesto non decide: %v", s)
	}
	td = todo(e.fin)
	if len(entriesOf(td["decisions"], "element_key", key)) != 0 || len(entriesOf(td["waiting"], "key", key)) != 1 {
		t.Fatalf("chi ha chiesto la trova in attesa: %v", td["waiting"])
	}
	e.fin.withReason("POST", "/api/v1/approvals/steps/"+s["id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": "x"}, "x", http.StatusForbidden)
	if stato(id) != "submitted" {
		t.Fatalf("non si è mosso: %s", stato(id))
	}
}

// Due passi (sponsor e poi l'organo): l'amministratore che ha chiesto li decide entrambi, e può prendere un passo su di sé.
func TestAdminDecidesAllSteps(t *testing.T) {
	e := newBudgetEnv(t, "bpas")
	e.baseTree()
	items := e.admin.do("GET", "/api/v1/approval-policies", nil, http.StatusOK)["items"].([]any)
	for _, x := range items {
		p := x.(map[string]any)
		if p["stage"] != "@budget" {
			continue
		}
		url := "/api/v1/approval-policies/" + p["id"].(string)
		det := e.admin.do("GET", url, nil, http.StatusOK)
		rules := det["rules"].(map[string]any)
		rules["rules"] = []any{map[string]any{"when": map[string]any{}, "steps": []any{stepRole("sponsor"), stepRole("sponsor")}}}
		e.admin.do("PUT", url, map[string]any{"version": det["version"], "rules": rules}, http.StatusOK)
	}
	key, id := e.budgetSubmitted(e.admin, "Due passi", e.sponsor.member)
	s := passoAttivo(t, e.admin, key)
	e.admin.withReason("POST", "/api/v1/approvals/steps/"+s["id"].(string)+"/decision", map[string]any{"decision": "approved"}, "urgente", http.StatusNoContent)
	s2 := passoAttivo(t, e.admin, key)
	if s2["id"] == s["id"] || s2["by_admin"] != true {
		t.Fatalf("secondo passo: %v", s2)
	}
	// «Riassegna…»: a sé stesso sì, anche se ha chiesto lui; chi non amministra no.
	e.fin.do("POST", "/api/v1/approvals/steps/"+s2["id"].(string)+"/reassign", map[string]any{"member_id": e.admin.member, "reason": "x"}, http.StatusUnprocessableEntity)
	e.admin.do("POST", "/api/v1/approvals/steps/"+s2["id"].(string)+"/reassign", map[string]any{"member_id": e.admin.member, "reason": "lo seguo io"}, http.StatusNoContent)
	if d := entriesOf(e.admin.do("GET", "/api/v1/todo", nil, http.StatusOK)["decisions"], "element_key", key); len(d) != 1 || d[0]["by_admin"] != true {
		t.Fatalf("il passo preso su di sé: %v", d)
	}
	e.admin.withReason("POST", "/api/v1/approvals/steps/"+s2["id"].(string)+"/decision", map[string]any{"decision": "approved"}, "urgente", http.StatusNoContent)
	if st := e.fin.do("GET", "/api/v1/finance/budgets/"+id, nil, http.StatusOK)["status"]; st != "approved" {
		t.Fatalf("approvato dopo due passi: %v", st)
	}
}

// Ogni tipo di approvazione, non solo il budget: ciò che l'amministratore ha chiesto e tocca a lui gli arriva, e il
// server gli chiede la motivazione invece di rifiutarlo. Un soggetto nuovo che mette un suo divieto fa fallire la prova.
func TestAdminDecidesEverySubject(t *testing.T) {
	e := newBudgetEnv(t, "bsog")
	ctx := context.Background()
	var def string
	if err := e.d.Owner.QueryRow(ctx, `select pg_get_constraintdef(oid) from pg_constraint where conrelid = 'approval_requests'::regclass
		and contype = 'c' and pg_get_constraintdef(oid) like '%stage_gate%'`).Scan(&def); err != nil {
		t.Fatal(err)
	}
	var subjects []string
	for _, p := range strings.Split(def, "'") {
		if p != "" && strings.Trim(p, "abcdefghijklmnopqrstuvwxyz_") == "" {
			subjects = append(subjects, p)
		}
	}
	if len(subjects) < 10 {
		t.Fatalf("soggetti delle approvazioni: %v (%s)", subjects, def)
	}
	key, element := e.request("Un soggetto alla volta")
	for _, who := range []*user{e.admin, e.sponsor} {
		for _, subject := range subjects {
			if subject == "timesheet" || subject == "assignment" { // il primo non ha un elemento, il secondo non si usa
				continue
			}
			var req, step string
			if err := e.d.InTenant(ctx, e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
				if err := tx.QueryRow(ctx, `insert into approval_requests (tenant_id, element_id, stage, subject, status, requested_by)
					values (app_tenant(), $1, 'Prova', $2, 'pending', $3) returning id::text`, element, subject, who.member).Scan(&req); err != nil {
					return err
				}
				if err := tx.QueryRow(ctx, `insert into approval_steps (tenant_id, request_id, ordinal, approver_member_id, decision)
					values (app_tenant(), $1, 1, $2, 'pending') returning id::text`, req, who.member).Scan(&step); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, `select approval_refresh_assignees($1)`, req)
				return err
			}); err != nil {
				t.Fatalf("%s: %v", subject, err)
			}
			inbox := entriesOf(who.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"], "step_id", step)
			res := who.doRaw("POST", "/api/v1/approvals/steps/"+step+"/decision", map[string]any{"decision": "approved"})
			if who == e.admin {
				if len(inbox) != 1 || inbox[0]["by_admin"] != true {
					t.Errorf("%s: non arriva all'amministratore che l'ha chiesta: %v", subject, inbox)
				}
				if res.status != http.StatusUnprocessableEntity || !strings.Contains(res.body, "validation.by_admin_reason") {
					t.Errorf("%s: l'amministratore deve poterla decidere, con la motivazione: %s", subject, fmt.Sprint(res))
				}
			} else if len(inbox) != 0 || res.status != http.StatusForbidden {
				t.Errorf("%s: chi l'ha chiesta e non amministra resta escluso: %v %s", subject, inbox, fmt.Sprint(res))
			}
			if err := e.d.InTenant(ctx, e.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
				_, err := tx.Exec(ctx, `update approval_requests set status = 'cancelled' where id = $1`, req)
				return err
			}); err != nil {
				t.Fatal(err)
			}
		}
	}
	_ = key
}
