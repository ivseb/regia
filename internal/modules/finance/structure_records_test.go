package finance

import (
	"encoding/json"
	"reflect"
	"testing"

	"regia/internal/modules/finance/internal/structuresql"
)

// jsonEqual confronta due valori dopo la serializzazione: l'ordine delle chiavi non conta, i null sì.
func jsonEqual(t *testing.T, got, want any) {
	t.Helper()
	norm := func(v any) any {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var out any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	if g, w := norm(got), norm(want); !reflect.DeepEqual(g, w) {
		t.Fatalf("json diverso\nottenuto: %v\natteso:   %v", g, w)
	}
}

func TestStructureAuditPayloadsKeepTheirKeys(t *testing.T) {
	prev := Settings{BaseCurrency: "EUR", PortfolioBasis: "residual", AlertThresholds: []int{80, 100}}
	jsonEqual(t, settingsAudit{PortfolioBasis: "envelope", AlertThresholds: []int{90}, Before: prev}, map[string]any{
		"labor_category_id": nil, "portfolio_fiscal_year_id": nil, "portfolio_basis": "envelope", "alert_thresholds": []int{90}, "before": prev})
	jsonEqual(t, portfolioSyncAudit{Basis: "residual"}, map[string]any{"budget_cents": nil, "basis": "residual"})
	env := int64(500)
	jsonEqual(t, fiscalYearAudit{Start: "2026-01-01", End: "2026-12-31", Status: "open", EnvelopeCents: &env},
		map[string]any{"start": "2026-01-01", "end": "2026-12-31", "status": "open", "envelope_cents": &env})
	jsonEqual(t, fiscalYearAudit{Start: "a", End: "b", Status: "open"}, map[string]any{"start": "a", "end": "b", "status": "open", "envelope_cents": nil})
	jsonEqual(t, orgUnitCreateAudit{Kind: "department"}, map[string]any{"parent_id": nil, "kind": "department"})
	jsonEqual(t, orgUnitMoveAudit{}, map[string]any{"parent_id": nil})
}

func TestFundingSourceAuditOmitsPreviousNameWhenUnchanged(t *testing.T) {
	jsonEqual(t, fundingSourceAudit{Name: "A", Active: true}, map[string]any{"name": "A", "active": true})
	jsonEqual(t, fundingSourceAudit{Name: "B", Active: false, PreviousName: "A"}, map[string]any{"name": "B", "active": false, "previous_name": "A"})
}

// Le politiche di partenza devono restare quelle lette dal motore delle approvazioni.
func TestStarterPolicyRulesKeepTheirShape(t *testing.T) {
	i64 := func(v int64) *int64 { return &v }
	role := func(r string) policyStep { return policyStep{Approvers: []policyApprover{{Role: r}}} }
	got := policyRules{Rules: []policyRule{
		{When: policyWhen{AmountLTE: i64(1_000_000)}, Steps: []policyStep{}},
		{Steps: []policyStep{role("pmo"), {Approvers: []policyApprover{{Body: "investment_committee"}}}}},
	}}
	want := map[string]any{"rules": []any{
		map[string]any{"when": map[string]any{"amount_lte": 1_000_000}, "steps": []any{}},
		map[string]any{"when": map[string]any{}, "steps": []any{
			map[string]any{"approvers": []map[string]string{{"role": "pmo"}}},
			map[string]any{"approvers": []map[string]string{{"body": "investment_committee"}}}}},
	}}
	jsonEqual(t, got, want)
}

func TestPatchedFieldsCountsOnlySetFlags(t *testing.T) {
	var p = emptyPatch()
	if n := patchedFields(p); n != 0 {
		t.Fatalf("attesi 0 campi, trovati %d", n)
	}
	p.SetName, p.SetMemberRole = true, true
	if n := patchedFields(p); n != 2 {
		t.Fatalf("attesi 2 campi, trovati %d", n)
	}
}

func emptyPatch() structuresql.PatchOrgUnitParams { return structuresql.PatchOrgUnitParams{} }
