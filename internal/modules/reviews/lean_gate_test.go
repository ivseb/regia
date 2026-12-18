package reviews

import (
	"testing"

	"regia/internal/engine"
)

// Le condizioni dei cancelli usano le chiavi inglesi dei fatti: il modello snello deve riconoscerle.
func TestLeanDefinitionRemovesAssessmentGates(t *testing.T) {
	w := &engine.Workflow{
		Gates: []engine.Gate{
			{Key: "assessments", Condition: "-open_mandatory_assessments: >0 -unfavorable_assessments: >0"},
			{Key: "estimate", Condition: "person_days: presente"},
		},
		Transitions: []engine.Transition{{To: "Approvazione", Gates: []string{"assessments", "estimate"}}},
	}
	if !LeanDefinition(w) {
		t.Fatal("la definizione doveva cambiare")
	}
	if len(w.Gates) != 1 || w.Gates[0].Key != "estimate" {
		t.Fatalf("cancelli rimasti: %+v", w.Gates)
	}
	if got := w.Transitions[0].Gates; len(got) != 1 || got[0] != "estimate" {
		t.Fatalf("cancelli del passaggio: %v", got)
	}
}

func TestBlocksOnUnfavorable(t *testing.T) {
	if !blocksOnUnfavorable("-open_mandatory_assessments: >0 -unfavorable_assessments: >0") {
		t.Fatal("il cancello si ferma sugli esiti non favorevoli")
	}
	if blocksOnUnfavorable("-open_mandatory_project_assessments: >0") {
		t.Fatal("il cancello guarda solo le valutazioni aperte")
	}
}
