package projects

import "testing"

// Le milestone interne a una parte (sotto un work package, non contrattuali) le fissa chi segue la parte:
// nate dopo la baseline non sono una variazione di perimetro. Quelle del progetto e quelle contrattuali sì.
func TestMilestoneInterneFuoriDalPerimetro(t *testing.T) {
	wp := "wp-1"
	p := &Plan{Baseline: &BaselineHead{}, Items: []Item{
		{ID: wp, Kind: TypeWorkPackage, InBaseline: true},
		{ID: "ms-interna", Kind: TypeMilestone, ParentID: &wp},
		{ID: "ms-contrattuale", Kind: TypeMilestone, ParentID: &wp, Contractual: true},
		{ID: "ms-progetto", Kind: TypeMilestone},
		{ID: "wp-nuovo", Kind: TypeWorkPackage},
	}}
	added, removed := scopeChanges(p)
	got := map[string]bool{}
	for _, a := range added {
		got[a.ID] = true
	}
	if len(added) != 3 || got["ms-interna"] || !got["ms-contrattuale"] || !got["ms-progetto"] || !got["wp-nuovo"] || len(removed) != 0 {
		t.Fatalf("perimetro: aggiunti %v, tolti %v", added, removed)
	}
}
