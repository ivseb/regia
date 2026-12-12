package demandprogetto

import (
	"slices"
	"testing"

	"regia/internal/engine"
)

// Un'organizzazione che ha applicato la prima stesura del modello lo riapplica: dal disegno non si salta più
// all'esecuzione, il messaggio del cancello è quello nuovo, e una seconda riapplicazione non cambia nulla.
func TestRiapplicaProgetto(t *testing.T) {
	w := &engine.Workflow{
		Initial: phaseDesign,
		Phases: []engine.Phase{{Name: phaseDesign, Category: "todo"}, {Name: "In pianificazione", Category: "todo"},
			{Name: "In esecuzione", Category: "in_progress"}},
		Gates: []engine.Gate{{Key: "costo_nel_budget", Condition: "costo_pianificato: <= {budget_approvato}",
			Message: "Il costo pianificato supera il budget approvato della richiesta: riduci il perimetro oppure chiedi una nuova versione del budget sulla richiesta"}},
		Transitions: []engine.Transition{
			{From: []string{"In pianificazione", phaseDesign}, To: "In esecuzione", Gates: []string{"costo_nel_budget"}},
			{From: []string{phaseDesign}, To: "In pianificazione"},
		},
	}
	changed, err := ProjectDefinition(w, nil)
	if err != nil || !changed {
		t.Fatalf("la riapplicazione deve correggere: changed=%v err=%v", changed, err)
	}
	if slices.Contains(w.Transitions[0].From, phaseDesign) || len(w.Transitions[0].From) != 1 {
		t.Fatalf("dal disegno non si salta all'esecuzione: %v", w.Transitions[0].From)
	}
	if w.Gates[0].Message != costGateMsg {
		t.Fatalf("messaggio del cancello: %q", w.Gates[0].Message)
	}
	if changed, _ := ProjectDefinition(w, nil); changed {
		t.Fatal("la seconda riapplicazione non deve cambiare nulla")
	}
}

// Il cancello «il progetto è partito» si aggiunge una volta sola al passaggio dal portafoglio all'esecuzione.
func TestRichiestaSegueIlProgetto(t *testing.T) {
	w := &engine.Workflow{Transitions: []engine.Transition{
		{From: []string{phasePortfolio}, To: phaseRunning},
		{From: []string{phasePortfolio}, To: "Sospesa"},
	}}
	if !followProjectGate(w) {
		t.Fatal("il cancello va aggiunto")
	}
	if !slices.Contains(w.Transitions[0].Gates, gateStarted) || len(w.Transitions[1].Gates) != 0 || len(w.Gates) != 1 {
		t.Fatalf("cancello sul solo passaggio all'esecuzione: %+v", w)
	}
	if followProjectGate(w) {
		t.Fatal("la seconda volta non cambia nulla")
	}
}

// Il controllo della stima nel tempo sta sul passaggio che chiede la verifica del budget, e riapplicando non si ripete.
func TestStimaNelTempoPrimaDelBudget(t *testing.T) {
	w := &engine.Workflow{Transitions: []engine.Transition{
		{From: []string{phaseTuning}, To: phaseBudget, Label: "Chiedi la verifica del budget"},
		{From: []string{phaseTuning}, To: phaseBudget, System: true},
		{From: []string{phaseCandidate}, To: phaseTuning},
	}}
	if !periodGate(w) {
		t.Fatal("la prima volta il controllo si aggiunge")
	}
	if !slices.Contains(w.Transitions[0].Gates, gatePeriod) || len(w.Transitions[1].Gates) != 0 || len(w.Transitions[2].Gates) != 0 || len(w.Gates) != 1 {
		t.Fatalf("il controllo sta solo sul passaggio a mano verso la verifica del budget: %+v", w.Transitions)
	}
	if periodGate(w) {
		t.Fatal("riapplicando non cambia più niente")
	}
}

// Anche la chiusura segue il progetto: il controllo sta sul passaggio a mano dall'esecuzione alla chiusura.
func TestRichiestaSiChiudeColProgetto(t *testing.T) {
	w := &engine.Workflow{Transitions: []engine.Transition{
		{From: []string{phaseRunning}, To: phaseClosed, Label: "Chiudi"},
		{From: []string{phaseRunning}, To: phaseClosed, System: true},
		{From: []string{phasePortfolio}, To: phaseRunning},
	}}
	if !closeWithProjectGate(w) {
		t.Fatal("la prima volta il controllo si aggiunge")
	}
	if !slices.Contains(w.Transitions[0].Gates, gateClosed) || len(w.Transitions[1].Gates) != 0 || len(w.Transitions[2].Gates) != 0 || len(w.Gates) != 1 {
		t.Fatalf("il controllo sta solo sul passaggio a mano verso la chiusura: %+v", w.Transitions)
	}
	if closeWithProjectGate(w) {
		t.Fatal("riapplicando non cambia più niente")
	}
}

// Il progetto parte quando ogni area ha accettato la sua parte: il controllo sta sul passaggio all'esecuzione.
func TestProgettoParteConLeParti(t *testing.T) {
	w := &engine.Workflow{Transitions: []engine.Transition{
		{From: []string{"In pianificazione"}, To: "In esecuzione", Gates: []string{"costo_nel_budget"}},
		{From: []string{"Disegno"}, To: "In pianificazione"},
		{From: []string{"In pianificazione"}, To: "In esecuzione", System: true},
	}}
	if !partsGate(w, "In pianificazione", "In esecuzione") {
		t.Fatal("la prima volta il controllo si aggiunge")
	}
	if !slices.Contains(w.Transitions[0].Gates, gateParts) || len(w.Transitions[1].Gates) != 0 || len(w.Transitions[2].Gates) != 0 {
		t.Fatalf("il controllo sta solo sul passaggio a mano verso l'esecuzione: %+v", w.Transitions)
	}
	if partsGate(w, "In pianificazione", "In esecuzione") {
		t.Fatal("riapplicando non cambia più niente")
	}
}
