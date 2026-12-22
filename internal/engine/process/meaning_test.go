package process

import (
	"strings"
	"testing"

	"regia/internal/engine/core"
)

func TestMeaningFallbackOnName(t *testing.T) {
	casi := map[string]string{
		"Bozza": core.MeaningDraft, "inviata": core.MeaningSent, "TRIAGE": core.MeaningTakenInCharge,
		"Valutazione": core.MeaningAssessment, "Stima di massima": core.MeaningAssessment, "Prioritizzazione": core.MeaningPriority,
		"Approvazione": core.MeaningApproval, "Pianificazione": core.MeaningApproved, "In esecuzione": core.MeaningExecution,
		"In pianificazione": core.MeaningPlanning, "In chiusura": core.MeaningClosure, "Altro": "",
	}
	for nome, want := range casi {
		if got := core.ResolveMeaning("", nome); got != want {
			t.Errorf("%q: %q, atteso %q", nome, got, want)
		}
	}
}

func TestDeclaredMeaningWins(t *testing.T) {
	if got := core.ResolveMeaning(core.MeaningApproved, "In portafoglio"); got != core.MeaningApproved {
		t.Fatalf("dichiarato: %q", got)
	}
	// Dichiarato diverso dal nome: vince il dichiarato.
	if got := core.ResolveMeaning(core.MeaningDraft, "Pianificazione"); got != core.MeaningDraft {
		t.Fatalf("dichiarato su nome noto: %q", got)
	}
}

func TestMeaningStateByMeaningSkipsOffPath(t *testing.T) {
	states := []core.State{
		{ID: "1", Name: "Sospesa", OffPath: true, Meaning: core.MeaningApproved},
		{ID: "2", Name: "In portafoglio", Meaning: core.MeaningApproved},
		{ID: "3", Name: "Altra", Meaning: core.MeaningApproved},
	}
	st, ok := core.StateByMeaning(states, core.MeaningApproved)
	if !ok || st.ID != "2" {
		t.Fatalf("attesa la prima sul percorso: %v %v", st, ok)
	}
	if _, ok := core.StateByMeaning(states, core.MeaningDraft); ok {
		t.Fatal("significato assente")
	}
	if _, ok := core.StateByMeaning(states, ""); ok {
		t.Fatal("significato vuoto")
	}
}

func TestMeaningResolvedStatuses(t *testing.T) {
	w := &core.Workflow{Phases: []core.Phase{{Name: "Bozza", Category: "todo"}, {Name: "Da valutare", Category: "todo", Meaning: core.MeaningAssessment}}}
	opts := []core.State{{ID: "a", Name: "Bozza"}, {ID: "b", Name: "Da valutare"}}
	got := core.PhaseStates(w, opts)
	if got[0].Meaning != core.MeaningDraft || got[1].Meaning != core.MeaningAssessment {
		t.Fatalf("significati risolti: %+v", got)
	}
}

func TestMeaningValidation(t *testing.T) {
	base := func() *core.Workflow {
		return &core.Workflow{Initial: "A", Phases: []core.Phase{
			{Name: "A", Category: "todo", Meaning: core.MeaningDraft},
			{Name: "B", Category: "in_progress", Meaning: core.MeaningApproved},
		}, Transitions: []core.Transition{{From: []string{"A"}, To: "B", Label: "Avanti"}}}
	}
	if core.HasErrors(Validate(base())) {
		t.Fatalf("processo valido rifiutato: %+v", Validate(base()))
	}
	w := base()
	w.Phases[1].Meaning = "inventato"
	if ps := Validate(w); !problemAt(ps, "phases[1].meaning") {
		t.Fatalf("significato fuori vocabolario accettato: %+v", ps)
	}
	w = base()
	w.Phases[1].Meaning = core.MeaningDraft
	if ps := Validate(w); !problemAt(ps, "phases[1].meaning") {
		t.Fatalf("significato doppio accettato: %+v", ps)
	}
	// Fuori percorso lo stesso significato è ammesso.
	w = base()
	w.Phases[1].Meaning, w.Phases[1].OffPath = core.MeaningDraft, true
	if ps := Validate(w); problemAt(ps, "phases[1].meaning") {
		t.Fatalf("fase fuori percorso rifiutata: %+v", ps)
	}
}

func problemAt(ps []core.Problem, path string) bool {
	for _, p := range ps {
		if p.Level == "error" && strings.HasPrefix(p.Path, path) {
			return true
		}
	}
	return false
}

// Il significato dichiarato da una fase non si ricava più dal nome di un'altra.
func TestDeclaredMeaningRemovesFallback(t *testing.T) {
	w := &core.Workflow{Phases: []core.Phase{
		{Name: "In portafoglio", Category: "in_progress", Meaning: core.MeaningApproved},
		{Name: "Pianificazione", Category: "in_progress"},
		{Name: "In esecuzione", Category: "in_progress"},
	}}
	options := []core.State{{ID: "1", Name: "In portafoglio"}, {ID: "2", Name: "Pianificazione"}, {ID: "3", Name: "In esecuzione"}}
	states := core.PhaseStates(w, options)
	if st, ok := core.StateByMeaning(states, core.MeaningApproved); !ok || st.ID != "1" {
		t.Fatalf("approvata: %v %v", st, ok)
	}
	if states[1].Meaning != "" {
		t.Fatalf("«Pianificazione» non deve più valere per nome: %q", states[1].Meaning)
	}
	if states[2].Meaning != core.MeaningExecution {
		t.Fatalf("«In esecuzione» resta per nome: %q", states[2].Meaning)
	}
}

func TestMeaningsByType(t *testing.T) {
	if got := core.MeaningsFor("business_request"); len(got) != 8 || got[3].Key != core.MeaningAssessment || len(got[3].Names) != 2 {
		t.Fatalf("richiesta: %v", got)
	}
	if got := core.MeaningsFor("project"); len(got) != 3 {
		t.Fatalf("progetto: %v", got)
	}
	if got := core.MeaningsFor("story"); len(got) != 0 {
		t.Fatalf("altri tipi: %v", got)
	}
}
