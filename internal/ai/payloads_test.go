package ai

import (
	"encoding/json"
	"testing"
)

// sameJSON confronta byte per byte il JSON della struct con quello della mappa che sostituisce:
// per i testi mandati al modello e per i dati del registro l'ordine delle chiavi non deve cambiare.
func sameJSON(t *testing.T, name string, got any, want map[string]any) {
	t.Helper()
	a, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	if string(a) != string(b) {
		t.Errorf("%s: %s, atteso %s", name, a, b)
	}
}

func TestPayloadsKeepMapContracts(t *testing.T) {
	budget := 12.5
	tokens := int64(900)
	sameJSON(t, "budgetWarning", budgetWarning{Percent: 85, Month: "2026-12"}, map[string]any{"percent": 85, "month": "2026-12"})
	sameJSON(t, "budgetWarningNotice", budgetWarningNotice{Event: "budget_warning", Percent: 85, Month: "2026-12"},
		map[string]any{"event": "budget_warning", "percent": 85, "month": "2026-12"})
	sameJSON(t, "settingsAudit", settingsAudit{Enabled: true, MaskPersonalData: true, RetentionDays: 90, FastModel: "a", DeepModel: "b",
		FastReasoning: "low", Routes: 2, MCPEnabled: true, MonthlyBudgetUSD: &budget, MonthlyTokenBudget: &tokens},
		map[string]any{"enabled": true, "mask_personal_data": true, "retention_days": 90, "fast_model": "a", "deep_model": "b",
			"fast_reasoning": "low", "deep_reasoning": "", "routes": 2, "mcp_enabled": true, "submit_analysis": false,
			"monthly_budget_usd": &budget, "monthly_token_budget": &tokens})
	sameJSON(t, "settingsAudit senza budget", settingsAudit{}, map[string]any{"enabled": false, "mask_personal_data": false, "retention_days": 0,
		"fast_model": "", "deep_model": "", "fast_reasoning": "", "deep_reasoning": "", "routes": 0, "mcp_enabled": false, "submit_analysis": false,
		"monthly_budget_usd": (*float64)(nil), "monthly_token_budget": (*int64)(nil)})
	sameJSON(t, "providerCreateAudit", providerCreateAudit{Kind: "x", BaseURL: "u", Key: true, Region: "r", ProjectID: "p"},
		map[string]any{"kind": "x", "base_url": "u", "key": true, "region": "r", "project_id": "p"})
	sameJSON(t, "providerUpdateAudit", providerUpdateAudit{BaseURL: "u", KeyChanged: true, Region: "r", ProjectID: "p"},
		map[string]any{"base_url": "u", "key_changed": true, "region": "r", "project_id": "p"})
	sameJSON(t, "providerTestAudit nullo", providerTestAudit{Models: 3, Model: "m"}, map[string]any{"models": 3, "model": "m", "no_tools": []string(nil)})
	sameJSON(t, "providerTestAudit", providerTestAudit{Models: 3, Model: "m", NoTools: []string{"z"}}, map[string]any{"models": 3, "model": "m", "no_tools": []string{"z"}})
	sameJSON(t, "proposalApplied", proposalApplied{Tool: "create"}, map[string]any{"tool": "create"})
	sameJSON(t, "wikiFailedNotice", wikiFailedNotice{Event: "wiki_failed", Code: "ai.x"}, map[string]any{"event": "wiki_failed", "code": "ai.x"})
	sameJSON(t, "triageLinkAudit", triageLinkAudit{AssetID: "a1"}, map[string]any{"asset_id": "a1"})
	sameJSON(t, "grcDraftAudit", grcDraftAudit{Kind: "k", Source: "s", Space: "sp"}, map[string]any{"kind": "k", "source": "s", "space": "sp"})
}

func TestBriefRequestKeepsKeyOrder(t *testing.T) {
	apps := []BriefApp{{Key: "A", Name: "n", Refs: []int{1}}}
	sources := []BriefSource{{ID: 1, Text: "t"}}
	sameJSON(t, "briefRequest", briefRequest{Apps: apps, Sources: sources}, map[string]any{"sources": sources, "apps": apps})
	sameJSON(t, "briefRequest vuoto", briefRequest{}, map[string]any{"sources": []BriefSource(nil), "apps": []BriefApp(nil)})
}

func TestBriefResultKeepsMapContract(t *testing.T) {
	answer := map[string]any{"title": "x"}
	sameJSON(t, "briefResult", briefResult{Answer: answer, Usage: briefUsage{Input: 10, Ms: 5, Output: 3, USD: 0.25}},
		map[string]any{"answer": answer, "usage": map[string]any{"input": int64(10), "output": int64(3), "ms": int64(5), "usd": 0.25}})
}
