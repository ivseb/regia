package process

import (
	"testing"

	"regia/internal/engine/core"
)

// Una fase rinominata resta la stessa per il programma, anche se il significato veniva solo dal nome.
func TestKeepMeanings(t *testing.T) {
	states := []core.State{
		{Name: "Prioritizzazione", Meaning: core.MeaningPriority},
		{Name: "Approvazione", Meaning: core.MeaningApproval},
		{Name: "Sospesa", OffPath: true},
	}
	w := &core.Workflow{Phases: []core.Phase{{Name: "Prioritizzazione"}, {Name: "Decisione"}}}
	keepMeanings(states, w, map[string]string{"approvazione": "Decisione"})
	if got := w.Phases[1].Meaning; got != core.MeaningApproval {
		t.Fatalf("significato della fase rinominata: %q", got)
	}
	// Tolta, non rinominata: quella che ne prende il posto resta ciò che era.
	w = &core.Workflow{Phases: []core.Phase{{Name: "Prioritizzazione"}}}
	keepMeanings(states, w, map[string]string{"approvazione": "Prioritizzazione"})
	if got := w.Phases[0].Meaning; got != "" {
		t.Fatalf("la fase che resta ha cambiato significato: %q", got)
	}
}

func TestRequireFixedPhases(t *testing.T) {
	s := &Service{coreService: &core.Service{}}
	s.FixedPhases("change", "Autorizzato")
	if err := s.requireFixedPhases("change", map[string]string{"autorizzato": "Via libera"}); err == nil {
		t.Fatal("una fase che il programma cerca per nome non si rinomina")
	}
	if err := s.requireFixedPhases("change", map[string]string{"registrato": "Nuovo"}); err != nil {
		t.Fatal(err)
	}
	if err := s.requireFixedPhases("story", map[string]string{"autorizzato": "Via libera"}); err != nil {
		t.Fatal(err)
	}
}
