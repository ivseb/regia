package remedy

import (
	"encoding/json"
	"testing"
	"time"

	"regia/internal/modules/devsecops/devboard"
)

// jsonEqualRemedy confronta due valori dopo la serializzazione: l'ordine delle chiavi non conta.
func jsonEqualRemedy(t *testing.T, got any, want map[string]any) {
	t.Helper()
	a, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(want)
	var x, y any
	_ = json.Unmarshal(a, &x)
	_ = json.Unmarshal(b, &y)
	xa, _ := json.Marshal(x)
	yb, _ := json.Marshal(y)
	if string(xa) != string(yb) {
		t.Fatalf("JSON diverso\nottenuto: %s\natteso:   %s", a, b)
	}
}

func TestFixLocksViewKeepsShape(t *testing.T) {
	url := "https://example.test/pr/1"
	v := FixLocksView{Locks: []devboard.FixLock{{Package: "lodash", Service: "web", Fix: "FX-3", Status: "ready", URL: &url}},
		Renovate: FixLocksRenovate{PackageRules: []FixLockRule{{MatchPackageNames: []string{"lodash"}, Enabled: false, Description: "d"}}}}
	jsonEqualRemedy(t, v, map[string]any{
		"locks":    []map[string]any{{"package": "lodash", "service": "web", "fix": "FX-3", "status": "ready", "url": url}},
		"renovate": map[string]any{"packageRules": []any{map[string]any{"matchPackageNames": []string{"lodash"}, "enabled": false, "description": "d"}}},
	})
	empty, _ := json.Marshal(FixLocksView{Locks: []devboard.FixLock{}, Renovate: FixLocksRenovate{PackageRules: []FixLockRule{}}})
	if string(empty) != `{"locks":[],"renovate":{"packageRules":[]}}` {
		t.Fatalf("liste vuote: %s", empty)
	}
}

func TestCampaignUpdateAuditOnlyChangedFields(t *testing.T) {
	due := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	jsonEqualRemedy(t, CampaignUpdateAudit{Number: 7, Title: true}, map[string]any{"number": 7, "title": true})
	jsonEqualRemedy(t, CampaignUpdateAudit{Number: 7, DueAt: &due, Owner: "m1"}, map[string]any{"number": 7, "due_at": due, "owner": "m1"})
	if (CampaignUpdateAudit{Number: 7}).Changed() {
		t.Fatal("senza modifiche non si scrive nel registro")
	}
}

func TestRemedyAuditKeys(t *testing.T) {
	due := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	jsonEqualRemedy(t, CampaignOpenAudit{Number: 2, Title: "t", CVE: "CVE-1", Package: "p", DueAt: due, Targets: 3, Upstream: true},
		map[string]any{"number": 2, "title": "t", "cve": "CVE-1", "package": "p", "due_at": due, "targets": 3, "upstream": true})
	jsonEqualRemedy(t, CampaignCloseAudit{Number: 2, Complete: true, Done: 3, Total: 3, Note: "n"},
		map[string]any{"number": 2, "complete": true, "done": 3, "total": 3, "note": "n"})
	jsonEqualRemedy(t, RecipeSaveAudit{Number: 1, Package: "p", Strategy: "direct", SafeVersion: "1.2", Parent: ""},
		map[string]any{"number": 1, "package": "p", "strategy": "direct", "safe_version": "1.2", "parent": ""})
	jsonEqualRemedy(t, RecipeDeleteAudit{Number: 1, Package: "p", Strategy: "direct", Campaigns: 4},
		map[string]any{"number": 1, "package": "p", "strategy": "direct", "campaigns": 4})
	jsonEqualRemedy(t, FixDecisionAudit{Number: 5, Decision: "approved", Level: "red", Note: "ok", ByAdmin: false},
		map[string]any{"number": 5, "decision": "approved", "level": "red", "note": "ok", "by_admin": false})
	jsonEqualRemedy(t, FixWithdrawAudit{Number: 5, Note: "n", Status: "ready"}, map[string]any{"number": 5, "note": "n", "status": "ready"})
	jsonEqualRemedy(t, RenovatePolicyAudit{Classes: map[string]string{"low": "3 giorni, none"}, Schedule: "weekly", BlockOverrides: true, LockFixes: false},
		map[string]any{"classes": map[string]string{"low": "3 giorni, none"}, "schedule": "weekly", "block_overrides": true, "lock_fixes": false})
	jsonEqualRemedy(t, RenovatePRAudit{Repository: "o/r", Path: "renovate.json", PullRequest: 9, URL: ""},
		map[string]any{"repository": "o/r", "path": "renovate.json", "pull_request": 9, "url": ""})
	jsonEqualRemedy(t, DependencyUpdatesAudit{Service: "s", Open: 2, PendingApproval: 1, Risky: 0, Config: true},
		map[string]any{"service": "s", "open": 2, "pending_approval": 1, "risky": 0, "config": true})
}
