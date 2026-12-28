package rbac

import "testing"

func TestWatchesCompanyFollowsTheWork(t *testing.T) {
	want := map[string]bool{
		"tenant_admin": true, "finance": true, "portfolio_manager": true, "auditor": true, "risk_manager": true,
		"incident_manager": true, "compliance_officer": true, "dpo": true, "continuity_manager": true, "access_manager": true,
		"devsecops_admin": true, "security_ops": true, "architect": true, "release_manager": true, "test_manager": true,
		"viewer": false, "editor": false, "assessor": false, "tester": false, "requester": false,
	}
	seen := 0
	for _, r := range SystemRoles {
		expected, listed := want[r.Key]
		if !listed {
			continue
		}
		seen++
		if got := WatchesCompany(Expand(r.Permissions)); got != expected {
			t.Errorf("%s: %v, atteso %v", r.Key, got, expected)
		}
	}
	if seen != len(want) {
		t.Fatalf("ruoli trovati %d su %d", seen, len(want))
	}
	// Un ruolo creato dall'organizzazione conta per ciò che permette, non per il nome.
	if !WatchesCompany([]string{ElementRead, FinanceRead}) || WatchesCompany(append([]string{ElementRead}, ModuleReads...)) {
		t.Fatal("conta il lavoro sull'azienda, non la sola consultazione dei registri")
	}
}
