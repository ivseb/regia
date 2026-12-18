//go:build devtools

package itest

import (
	"net/http"
	"testing"
)

// «Chi approva» per le politiche senza tipo unico (budget): il costruttore usa i dati comuni a richieste e
// progetti, e il server accetta nella condizione libera solo quelli.
func TestWhoApprovesConditionWithoutType(t *testing.T) {
	e := newBudgetEnv(t, "cnt")
	var id string
	for _, it := range e.admin.do("GET", "/api/v1/approval-policies?area=budget", nil, http.StatusOK)["items"].([]any) {
		m := it.(map[string]any)
		id = m["id"].(string)
		ft := m["fact_types"].([]any)
		if m["fact_type"] != "" || len(ft) != 2 || ft[0] != "business_request" || ft[1] != "project" {
			t.Fatalf("tipi della politica del budget: %v", m)
		}
	}
	if id == "" {
		t.Fatal("manca la politica del budget")
	}
	keys := map[string]bool{}
	for _, f := range e.admin.do("GET", "/api/v1/conditions/common-facts?types=business_request,project", nil, http.StatusOK)["facts"].([]any) {
		keys[f.(map[string]any)["key"].(string)] = true
	}
	// Comuni: i dati di base. Non comuni: quelli della sola richiesta (stima, driver).
	if !keys["state"] || !keys["category"] || keys["estimate_max"] || keys["driver"] {
		t.Fatalf("dati comuni: %v", keys)
	}
	url := "/api/v1/approval-policies/" + id
	det := e.admin.do("GET", url, nil, http.StatusOK)
	sponsor := map[string]any{"role": "sponsor"}
	rules := func(cond string) map[string]any {
		return map[string]any{"outcomes": det["rules"].(map[string]any)["outcomes"], "rules": []map[string]any{
			{"when": map[string]any{"if": cond}, "steps": []any{map[string]any{"approvers": []any{sponsor}}}},
			{"when": map[string]any{}, "steps": []any{}},
		}}
	}
	r := e.admin.doRaw("PUT", url, map[string]any{"version": det["version"], "rules": rules("estimate_max: >100000")})
	if r.status != http.StatusUnprocessableEntity || errorCode(r) != "validation.who_approves.if_fact_not_common" {
		t.Fatalf("un dato non comune: %d %s", r.status, r.body)
	}
	r = e.admin.doRaw("PUT", url, map[string]any{"version": det["version"], "rules": rules("category: in_progress")})
	if r.status != http.StatusOK {
		t.Fatalf("un dato comune: %d %s", r.status, r.body)
	}
}
