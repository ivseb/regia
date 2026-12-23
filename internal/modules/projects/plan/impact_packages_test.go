package plan

import (
	"testing"

	"regia/internal/engine"
)

func TestStateForFollowsThePathNotTheNames(t *testing.T) {
	states := []engine.State{
		{Name: "Bozza di parte", Category: "todo"},
		{Name: "Offerta al team", Category: "todo"},
		{Name: "Presa in carico", Category: "in_progress", Meaning: engine.MeaningAccepted},
		{Name: "Al lavoro", Category: "in_progress"},
		{Name: "Consegnata", Category: "done"},
		{Name: "Lasciata", Category: "cancelled", OffPath: true},
	}
	for category, want := range map[string]string{"todo": "", "in_progress": "Al lavoro", "done": "Consegnata", "cancelled": "Lasciata"} {
		if got := stateFor(states, category); got != want {
			t.Errorf("%s: %q, atteso %q", category, got, want)
		}
	}
	if got := stateFor(states[:3], "in_progress"); got != "Presa in carico" {
		t.Errorf("senza una fase dopo l'accettazione: %q", got)
	}
}
