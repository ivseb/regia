package admin

import (
	"slices"
	"testing"
)

func TestEffectiveAccessKeepsDistinctScopesAndActiveSources(t *testing.T) {
	grants := []AccessGrant{
		{Scope: "tenant", State: "active", Permissions: []string{"element.read", "element.read"}},
		{Scope: "tenant", State: "active", Permissions: []string{"element.read"}},
		{Scope: "tenant", State: "expired", Permissions: []string{"element.read", "element.write"}},
		{Scope: "tenant", State: "scheduled", Permissions: []string{"element.write"}},
		{Scope: "unit", ScopeID: "one", ScopeName: "Team", State: "active", Permissions: []string{"element.read"}},
		{Scope: "unit", ScopeID: "two", ScopeName: "Team", State: "active", Permissions: []string{"element.read"}},
	}
	got := effectiveAccess(grants, true)
	if len(got) != 3 || !slices.Equal(got[0].From, []int{0, 1}) || got[1].ScopeID != "one" || got[2].ScopeID != "two" {
		t.Fatalf("permessi effettivi: %+v", got)
	}
	if got := effectiveAccess(grants, false); len(got) != 0 {
		t.Fatalf("permessi di un account senza accesso: %+v", got)
	}
}
