package numbers

import (
	"testing"

	"regia/internal/modules/projects/core"
)

// Le milestone interne a una parte (sotto un work package, non contrattuali) le fissa chi segue la parte:
// nate dopo la baseline non sono una variazione di perimetro. Quelle del progetto e quelle contrattuali sì.
func TestInternalMilestonesOutOfScope(t *testing.T) {
	wp := "wp-1"
	p := &core.Plan{Baseline: &core.BaselineHead{}, Items: []core.Item{
		{ID: wp, Kind: core.TypeWorkPackage, InBaseline: true},
		{ID: "ms-interna", Kind: core.TypeMilestone, ParentID: &wp},
		{ID: "ms-contrattuale", Kind: core.TypeMilestone, ParentID: &wp, Contractual: true},
		{ID: "ms-progetto", Kind: core.TypeMilestone},
		{ID: "wp-nuovo", Kind: core.TypeWorkPackage},
	}}
	added, removed := ScopeChanges(p)
	got := map[string]bool{}
	for _, a := range added {
		got[a.ID] = true
	}
	if len(added) != 3 || got["ms-interna"] || !got["ms-contrattuale"] || !got["ms-progetto"] || !got["wp-nuovo"] || len(removed) != 0 {
		t.Fatalf("perimetro: aggiunti %v, tolti %v", added, removed)
	}
}
