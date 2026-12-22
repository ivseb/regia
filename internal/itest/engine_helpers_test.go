//go:build devtools

// Aiuti per le prove del nucleo (processi e regole).

package itest

import (
	"slices"
	"testing"

	"regia/internal/engine"
)

// Regola predefinita della pubblicazione: oltre alle fasi iniziali passano alla versione nuova le fasi
// di cui la bozza cambia i passaggi in uscita (ChangedExits).
func testRuleExitsChanged(t *testing.T) {
	t.Helper()
	prev := &engine.Workflow{
		Phases: []engine.Phase{
			{Name: "Bozza", Category: "todo"}, {Name: "Valutazione", Category: "in_progress"},
			{Name: "Chiusa", Category: "done"}, {Name: "Ritirata", Category: "cancelled", OffPath: true},
			{Name: "Sospesa", Category: "in_progress", OffPath: true},
		},
		Initial: "Bozza",
		Transitions: []engine.Transition{
			{From: []string{"Bozza"}, To: "Valutazione", Label: "Invia", Roles: []string{"requester", "sponsor"}},
			{From: []string{"Valutazione"}, To: "Chiusa", Label: "Chiudi", Gates: []string{"g1"}},
			{From: []string{"Valutazione"}, To: "Sospesa", Label: "Sospendi"},
			{From: []string{"Bozza", "Valutazione"}, To: "Ritirata", Label: "Ritira"},
		},
		Gates: []engine.Gate{{Key: "g1", Name: "Stima", Condition: "stima presente"}},
	}
	clone := func(fn func(w *engine.Workflow)) *engine.Workflow {
		w := *prev
		w.Phases = slices.Clone(prev.Phases)
		w.Gates = slices.Clone(prev.Gates)
		w.Transitions = nil
		for _, tr := range prev.Transitions {
			tr.From, tr.Roles, tr.Gates = slices.Clone(tr.From), slices.Clone(tr.Roles), slices.Clone(tr.Gates)
			w.Transitions = append(w.Transitions, tr)
		}
		fn(&w)
		return &w
	}
	mode := func(next *engine.Workflow, phase string) string {
		return engine.DefaultTransitionRule(prev, next).ModeOf(phase)
	}

	// Uscita aggiunta da Ritirata (anche scritta con altre maiuscole): Ritirata passa alla nuova.
	resume := clone(func(w *engine.Workflow) {
		w.Transitions = append(w.Transitions, engine.Transition{From: []string{"ritirata"}, To: "Bozza", Label: "Riprendi"})
	})
	if mode(resume, "Ritirata") != engine.ModeAuto || mode(resume, "Valutazione") != engine.ModeStay || mode(resume, "Bozza") != engine.ModeAuto {
		t.Fatalf("uscita aggiunta: %v", engine.DefaultTransitionRule(prev, resume))
	}
	if got := engine.ChangedExits(prev, resume); !slices.Equal(got, []string{"Ritirata"}) {
		t.Fatalf("fasi con le uscite cambiate: %v", got)
	}

	// Uscite invariate: ordine dei passaggi e dei ruoli diverso, etichetta e nome del controllo cambiati.
	same := clone(func(w *engine.Workflow) {
		slices.Reverse(w.Transitions)
		w.Transitions[len(w.Transitions)-1].Roles = []string{"sponsor", "requester"}
		w.Transitions[0].Label = "Ritira la richiesta"
		w.Gates[0].Name = "Stima fatta"
	})
	if got := engine.ChangedExits(prev, same); len(got) != 0 {
		t.Fatalf("uscite invariate segnate come cambiate: %v", got)
	}
	if mode(same, "Valutazione") != engine.ModeStay || mode(same, "Ritirata") != engine.ModeStay || mode(same, "Bozza") != engine.ModeAuto {
		t.Fatalf("uscite invariate: %v", engine.DefaultTransitionRule(prev, same))
	}

	// Cambia ciò che decide il percorso: ruoli, destinazione, condizione del controllo, passaggio da «*».
	for name, c := range map[string]struct {
		fn    func(w *engine.Workflow)
		phase string
	}{
		"ruoli":        {func(w *engine.Workflow) { w.Transitions[0].Roles = []string{"requester"} }, "Bozza"},
		"destinazione": {func(w *engine.Workflow) { w.Transitions[2].To = "Chiusa" }, "Valutazione"},
		"controllo":    {func(w *engine.Workflow) { w.Gates[0].Condition = "stima > 0" }, "Valutazione"},
		"condizione":   {func(w *engine.Workflow) { w.Transitions[1].When = "importo < 1000" }, "Valutazione"},
		"da qualunque": {func(w *engine.Workflow) {
			w.Transitions = append(w.Transitions, engine.Transition{From: []string{"*"}, To: "Sospesa"})
		}, "Valutazione"},
	} {
		next := clone(c.fn)
		if !slices.Contains(engine.ChangedExits(prev, next), c.phase) || mode(next, c.phase) != engine.ModeAuto {
			t.Fatalf("%s: %s dovrebbe passare alla nuova (%v)", name, c.phase, engine.ChangedExits(prev, next))
		}
	}
	// Il passaggio da «*» non esce dalle fasi terminali.
	if slices.Contains(engine.ChangedExits(prev, clone(func(w *engine.Workflow) {
		w.Transitions = append(w.Transitions, engine.Transition{From: []string{"*"}, To: "Sospesa"})
	})), "Ritirata") {
		t.Fatal("«*» non vale per una fase terminale")
	}

	// Fase sparita nella bozza: non passa per le uscite (resta), anche se le altre cambiano.
	gone := clone(func(w *engine.Workflow) {
		w.Phases = slices.DeleteFunc(w.Phases, func(p engine.Phase) bool { return p.Name == "Sospesa" })
		w.Transitions = slices.DeleteFunc(w.Transitions, func(tr engine.Transition) bool { return tr.To == "Sospesa" })
	})
	if slices.Contains(engine.ChangedExits(prev, gone), "Sospesa") || mode(gone, "Sospesa") != engine.ModeStay {
		t.Fatalf("fase sparita: %v", engine.DefaultTransitionRule(prev, gone))
	}
	if mode(gone, "Valutazione") != engine.ModeAuto {
		t.Fatal("Valutazione perde l'uscita verso Sospesa: dovrebbe passare alla nuova")
	}
	// Fase iniziale sparita: resta «auto» come prima (l'anteprima la segna «manuale»).
	noInit := clone(func(w *engine.Workflow) { w.Phases[0].Name = "Richiesta" })
	if mode(noInit, "Bozza") != engine.ModeAuto {
		t.Fatal("fase iniziale: resta auto")
	}
}
