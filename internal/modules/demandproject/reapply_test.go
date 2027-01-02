package demandproject

import (
	"slices"
	"testing"

	"regia/internal/engine"
	"regia/internal/modules/reviews"
)

// Un'organizzazione che ha applicato la prima stesura del modello lo riapplica: dal disegno non si salta più
// all'esecuzione, il messaggio del cancello è quello nuovo, e una seconda riapplicazione non cambia nulla.
func TestReapplyProject(t *testing.T) {
	w := &engine.Workflow{
		Initial: phaseDesign,
		Phases: []engine.Phase{{Name: phaseDesign, Category: "todo"}, {Name: "In pianificazione", Category: "todo"},
			{Name: "In esecuzione", Category: "in_progress"}},
		Gates: []engine.Gate{{Key: "costo_nel_budget", Condition: "planned_cost: <= {approved_budget}",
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
func TestRequestFollowsProject(t *testing.T) {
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
func TestEstimateOverTimeBeforeBudget(t *testing.T) {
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
func TestRequestClosesWithProject(t *testing.T) {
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
func TestProjectStartsWithParties(t *testing.T) {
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
	if g := w.Gates[0]; g.Key != gateParts || !g.Warn {
		t.Fatalf("un'area che non ha ancora accettato si dice, ma non ferma il progetto: %+v", g)
	}
	w.Gates[0].Warn = false // l'organizzazione vuole che fermi
	if partsGate(w, "In pianificazione", "In esecuzione") || w.Gates[0].Warn {
		t.Fatal("riapplicando non cambia più niente")
	}
}

// Le valutazioni per ogni applicazione servono a chi non ne apre già sul progetto: insieme farebbero due volte le
// stesse domande.
func TestProjectReviewsOpenOnce(t *testing.T) {
	perApplication := func(rules []engine.Rule) bool {
		w := &engine.Workflow{Initial: "In pianificazione", Rules: rules,
			Phases:      []engine.Phase{{Name: "In pianificazione", Category: "todo"}, {Name: "In esecuzione", Category: "in_progress"}},
			Transitions: []engine.Transition{{From: []string{"In pianificazione"}, To: "In esecuzione"}}}
		if _, err := ProjectDefinition(w, []ReviewRef{{Key: "design_review_wp", Name: "Design review"}}); err != nil {
			t.Fatal(err)
		}
		return slices.ContainsFunc(w.Rules, func(r engine.Rule) bool { return r.Key == "dp_valuta_design_review_wp" })
	}
	if !perApplication(nil) {
		t.Error("senza valutazioni sul progetto si aprono quelle delle applicazioni")
	}
	if perApplication([]engine.Rule{{Key: "sizing", On: "create", Actions: []engine.Action{{Kind: reviews.ActionOpen, Ref: "project_size"}}}}) {
		t.Error("il processo valuta già il progetto: niente valutazioni per applicazione")
	}
}

// La dimensione del progetto si indica prima di lasciare il disegno: il controllo sta sul passaggio a mano verso la
// pianificazione e porta al campo. Riapplicando non si ripete, e chi lo ha staccato dal passaggio non se lo ritrova.
func TestSizingBeforePlanning(t *testing.T) {
	w := &engine.Workflow{Transitions: []engine.Transition{
		{From: []string{phaseDesign}, To: "In pianificazione", Gates: []string{"coordinatore"}},
		{From: []string{"In pianificazione"}, To: "In esecuzione"},
		{From: []string{phaseDesign}, To: "In pianificazione", System: true},
	}}
	if !sizeGate(w, "In pianificazione") {
		t.Fatal("la prima volta il controllo si aggiunge")
	}
	if !slices.Contains(w.Transitions[0].Gates, gateSize) || len(w.Transitions[1].Gates) != 0 || len(w.Transitions[2].Gates) != 0 || len(w.Gates) != 1 {
		t.Fatalf("il controllo sta solo sul passaggio a mano dal disegno alla pianificazione: %+v", w.Transitions)
	}
	if g := w.Gates[0]; g.Condition != "project_size: presente" || g.Name != "La dimensione del progetto è indicata" {
		t.Fatalf("il controllo guarda il campo della dimensione: %+v", g)
	}
	if r := engine.GateRemedy(w.Gates[0]); r == nil || r.Kind != "field" || r.Target != "project_size" {
		t.Fatalf("il rimedio porta al campo: %+v", r)
	}
	w.Transitions[0].Gates = []string{"coordinatore"} // l'organizzazione lo stacca dal passaggio
	if sizeGate(w, "In pianificazione") || slices.Contains(w.Transitions[0].Gates, gateSize) {
		t.Fatal("riapplicando non cambia più niente")
	}
}

// Prima che il progetto parta il business recepisce stime e piano: tra la pianificazione e l'esecuzione c'è una
// fase di attesa, chi coordina ci arriva con i controlli dell'avvio e con il referente di business nominato, e
// l'avvio spetta a quel ruolo. Riapplicando non cambia più niente.
func TestBusinessRecepisceStimeEPiano(t *testing.T) {
	w := &engine.Workflow{
		Phases: []engine.Phase{{Name: phaseDesign, Category: "todo"}, {Name: "In pianificazione", Category: "todo", Color: "#6B7280"},
			{Name: "In esecuzione", Category: "in_progress"}, {Name: "Sospeso", Category: "in_progress", OffPath: true}},
		Transitions: []engine.Transition{
			{From: []string{"In pianificazione"}, To: "In esecuzione", Label: "Avvia l'esecuzione", Gates: []string{"costo_nel_budget", gateParts}, Confirm: engine.ConfirmStart},
			{From: []string{"In pianificazione", "In esecuzione"}, To: "Sospeso", Label: "Sospendi"},
			{From: []string{phaseDesign}, To: "In pianificazione"},
		},
	}
	if !businessStep(w, "In pianificazione", "In esecuzione") {
		t.Fatal("la prima volta il passo si aggiunge")
	}
	if w.Phases[2].Name != phaseBusiness || w.Phases[2].Category != "todo" || w.Phases[2].Labels["en"] == "" {
		t.Fatalf("la fase di attesa sta tra la pianificazione e l'esecuzione: %+v", w.Phases)
	}
	ask := w.Transitions[0]
	if ask.To != phaseBusiness || len(ask.From) != 1 || ask.From[0] != "In pianificazione" || len(ask.Roles) != 0 ||
		!slices.Equal(ask.Gates, []string{"costo_nel_budget", gateParts, gateBusiness}) {
		t.Fatalf("dalla pianificazione si chiede al business, con i controlli dell'avvio e il referente nominato: %+v", ask)
	}
	for _, tr := range w.Transitions {
		if !tr.System && tr.To == "In esecuzione" && slices.Contains(tr.From, "In pianificazione") {
			t.Fatalf("dalla pianificazione non si salta più all'esecuzione: %+v", tr)
		}
	}
	start := w.Transitions[len(w.Transitions)-2]
	if start.To != "In esecuzione" || !slices.Equal(start.From, []string{phaseBusiness}) || !slices.Equal(start.Roles, []string{roleBusiness}) ||
		start.Confirm != engine.ConfirmStart || !slices.Equal(start.Gates, []string{"costo_nel_budget", gateParts}) {
		t.Fatalf("l'avvio spetta a chi rappresenta il business: %+v", start)
	}
	if back := w.Transitions[len(w.Transitions)-1]; back.To != "In pianificazione" || !slices.Equal(back.From, []string{phaseBusiness}) {
		t.Fatalf("dall'attesa si torna alla pianificazione: %+v", back)
	}
	if !slices.Contains(w.Transitions[1].From, phaseBusiness) {
		t.Fatalf("dall'attesa si sospende come dalla pianificazione: %+v", w.Transitions[1])
	}
	// Se il referente manca il passaggio lo dice, e il rimedio porta a Persone e ruoli.
	g := w.Gates[slices.IndexFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateBusiness })]
	if r := engine.GateRemedy(g); g.Condition != "role.business_owner: presente" || r == nil || r.Kind != "roles" {
		t.Fatalf("senza referente di business il rimedio porta ai ruoli: %+v %+v", g, r)
	}
	if businessStep(w, "In pianificazione", "In esecuzione") {
		t.Fatal("riapplicando non cambia più niente")
	}
	// Un processo senza passaggio a mano dalla pianificazione all'esecuzione resta com'è.
	other := &engine.Workflow{Phases: []engine.Phase{{Name: "In pianificazione"}, {Name: "Analisi"}, {Name: "In esecuzione"}},
		Transitions: []engine.Transition{{From: []string{"In pianificazione"}, To: "Analisi"}, {From: []string{"Analisi"}, To: "In esecuzione"}}}
	if businessStep(other, "In pianificazione", "In esecuzione") || len(other.Phases) != 3 {
		t.Fatal("senza un avvio a mano dalla pianificazione non si tocca il processo")
	}
}
