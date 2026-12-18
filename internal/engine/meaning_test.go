package engine

import (
	"strings"
	"testing"
)

func TestMeaningFallbackOnName(t *testing.T) {
	casi := map[string]string{
		"Bozza": MeaningDraft, "inviata": MeaningSent, "TRIAGE": MeaningTakenInCharge,
		"Valutazione": MeaningAssessment, "Stima di massima": MeaningAssessment, "Prioritizzazione": MeaningPriority,
		"Approvazione": MeaningApproval, "Pianificazione": MeaningApproved, "In esecuzione": MeaningExecution,
		"In pianificazione": MeaningPlanning, "In chiusura": MeaningClosure, "Altro": "",
	}
	for nome, want := range casi {
		if got := ResolveMeaning("", nome); got != want {
			t.Errorf("%q: %q, atteso %q", nome, got, want)
		}
	}
}

func TestDeclaredMeaningWins(t *testing.T) {
	if got := ResolveMeaning(MeaningApproved, "In portafoglio"); got != MeaningApproved {
		t.Fatalf("dichiarato: %q", got)
	}
	// Dichiarato diverso dal nome: vince il dichiarato.
	if got := ResolveMeaning(MeaningDraft, "Pianificazione"); got != MeaningDraft {
		t.Fatalf("dichiarato su nome noto: %q", got)
	}
}

func TestMeaningStateByMeaningSkipsOffPath(t *testing.T) {
	states := []State{
		{ID: "1", Name: "Sospesa", OffPath: true, Meaning: MeaningApproved},
		{ID: "2", Name: "In portafoglio", Meaning: MeaningApproved},
		{ID: "3", Name: "Altra", Meaning: MeaningApproved},
	}
	st, ok := StateByMeaning(states, MeaningApproved)
	if !ok || st.ID != "2" {
		t.Fatalf("attesa la prima sul percorso: %v %v", st, ok)
	}
	if _, ok := StateByMeaning(states, MeaningDraft); ok {
		t.Fatal("significato assente")
	}
	if _, ok := StateByMeaning(states, ""); ok {
		t.Fatal("significato vuoto")
	}
}

func TestMeaningResolvedStatuses(t *testing.T) {
	w := &Workflow{Phases: []Phase{{Name: "Bozza", Category: "todo"}, {Name: "Da valutare", Category: "todo", Meaning: MeaningAssessment}}}
	opts := []State{{ID: "a", Name: "Bozza"}, {ID: "b", Name: "Da valutare"}}
	got := phaseStates(w, opts)
	if got[0].Meaning != MeaningDraft || got[1].Meaning != MeaningAssessment {
		t.Fatalf("significati risolti: %+v", got)
	}
}

func TestMeaningValidation(t *testing.T) {
	base := func() *Workflow {
		return &Workflow{Initial: "A", Phases: []Phase{
			{Name: "A", Category: "todo", Meaning: MeaningDraft},
			{Name: "B", Category: "in_progress", Meaning: MeaningApproved},
		}, Transitions: []Transition{{From: []string{"A"}, To: "B", Label: "Avanti"}}}
	}
	if HasErrors(Validate(base())) {
		t.Fatalf("processo valido rifiutato: %+v", Validate(base()))
	}
	w := base()
	w.Phases[1].Meaning = "inventato"
	if ps := Validate(w); !problemAt(ps, "phases[1].meaning") {
		t.Fatalf("significato fuori vocabolario accettato: %+v", ps)
	}
	w = base()
	w.Phases[1].Meaning = MeaningDraft
	if ps := Validate(w); !problemAt(ps, "phases[1].meaning") {
		t.Fatalf("significato doppio accettato: %+v", ps)
	}
	// Fuori percorso lo stesso significato è ammesso.
	w = base()
	w.Phases[1].Meaning, w.Phases[1].OffPath = MeaningDraft, true
	if ps := Validate(w); problemAt(ps, "phases[1].meaning") {
		t.Fatalf("fase fuori percorso rifiutata: %+v", ps)
	}
}

func problemAt(ps []Problem, path string) bool {
	for _, p := range ps {
		if p.Level == "error" && strings.HasPrefix(p.Path, path) {
			return true
		}
	}
	return false
}

// Il significato dichiarato da una fase non si ricava più dal nome di un'altra.
func TestDeclaredMeaningRemovesFallback(t *testing.T) {
	w := &Workflow{Phases: []Phase{
		{Name: "In portafoglio", Category: "in_progress", Meaning: MeaningApproved},
		{Name: "Pianificazione", Category: "in_progress"},
		{Name: "In esecuzione", Category: "in_progress"},
	}}
	options := []State{{ID: "1", Name: "In portafoglio"}, {ID: "2", Name: "Pianificazione"}, {ID: "3", Name: "In esecuzione"}}
	states := phaseStates(w, options)
	if st, ok := StateByMeaning(states, MeaningApproved); !ok || st.ID != "1" {
		t.Fatalf("approvata: %v %v", st, ok)
	}
	if states[1].Meaning != "" {
		t.Fatalf("«Pianificazione» non deve più valere per nome: %q", states[1].Meaning)
	}
	if states[2].Meaning != MeaningExecution {
		t.Fatalf("«In esecuzione» resta per nome: %q", states[2].Meaning)
	}
}

func TestMeaningsByType(t *testing.T) {
	if got := MeaningsFor("business_request"); len(got) != 8 || got[3].Key != MeaningAssessment || len(got[3].Names) != 2 {
		t.Fatalf("richiesta: %v", got)
	}
	if got := MeaningsFor("project"); len(got) != 3 {
		t.Fatalf("progetto: %v", got)
	}
	if got := MeaningsFor("story"); len(got) != 0 {
		t.Fatalf("altri tipi: %v", got)
	}
}
