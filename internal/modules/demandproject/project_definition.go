package demandproject

import (
	"errors"
	"slices"
	"strings"

	"regia/internal/engine"
	"regia/internal/modules/projects"
	"regia/internal/modules/regulated"
	"regia/internal/modules/reviews"
)

// ReviewRef è un tipo di valutazione con il nome che l'organizzazione gli dà.
type ReviewRef struct{ Key, Name string }

// Condizioni con cui si aprono le valutazioni dei work package, per tipo (fatti del work package); le altre sempre.
var wpReviewWhen = map[string]string{
	"security_review_wp": "criticality: high, critical",
	"application_dpia":   "data_classification: personal, special",
}

// partsGate: quando il progetto sta per partire si dice se qualche area non ha ancora preso in carico la sua parte. È un
// avviso: chi coordina può andare avanti e coinvolgere l'area dopo. Il controllo sta sul passaggio dalla pianificazione
// all'esecuzione; un'organizzazione che vuole fermare il progetto lo rende bloccante dall'editor del processo.
func partsGate(w *engine.Workflow, planning, running string) bool {
	changed := false
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateParts }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gateParts, Name: "Ogni area ha accettato la sua parte",
			Condition: projects.FactPartsToAccept + ": <1", Message: partsMsg, Warn: true})
		changed = true
	}
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if t.System || !strings.EqualFold(t.To, running) || slices.Contains(t.Gates, gateParts) ||
			!slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, planning) }) {
			continue
		}
		t.Gates = append(t.Gates, gateParts)
		changed = true
	}
	return changed
}

// hasFrom dice se il passaggio parte dalla fase (senza distinguere maiuscole e minuscole).
func hasFrom(t *engine.Transition, phase string) bool {
	return slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, phase) })
}

// sizeGate: chi coordina indica la dimensione del progetto prima di lasciare il disegno. Il controllo sta sul
// passaggio dal disegno alla pianificazione e porta al campo. Si aggiunge una volta sola: se il processo lo ha già,
// resta come l'organizzazione lo ha lasciato (chi non lo vuole lo stacca dal passaggio nell'editor del processo).
func sizeGate(w *engine.Workflow, planning string) bool {
	if planning == "" || slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateSize }) {
		return false
	}
	w.Gates = append(w.Gates, engine.Gate{Key: gateSize, Name: "La dimensione del progetto è indicata",
		Condition: regulated.SizeFieldKey + ": presente", Message: sizeMsg})
	for i := range w.Transitions {
		if t := &w.Transitions[i]; !t.System && strings.EqualFold(t.To, planning) && hasFrom(t, phaseDesign) {
			t.Gates = append(t.Gates, gateSize)
		}
	}
	return true
}

// businessStep: prima che il progetto parta il business recepisce stime e piano. Tra la pianificazione e
// l'esecuzione c'è una fase di attesa: chi coordina ci porta il progetto quando stime e piano sono pronti (con i
// controlli che prima stavano sull'avvio), e l'avvio spetta a chi rappresenta il business sul progetto. Se quel
// ruolo non è assegnato il passaggio lo dice, e porta a Persone e ruoli. Si aggiunge una volta sola: se la fase c'è
// già resta come l'organizzazione l'ha lasciata. Senza un passaggio a mano dalla pianificazione all'esecuzione
// (processi con altre fasi in mezzo) non fa nulla.
func businessStep(w *engine.Workflow, planning, running string) bool {
	if planning == "" || running == "" || slices.ContainsFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, phaseBusiness) }) {
		return false
	}
	at := slices.IndexFunc(w.Transitions, func(t engine.Transition) bool {
		return !t.System && strings.EqualFold(t.To, running) && hasFrom(&t, planning)
	})
	pos := slices.IndexFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, planning) })
	if at < 0 || pos < 0 {
		return false
	}
	start := w.Transitions[at] // l'avvio di oggi: etichetta, conferma e controlli passano al passaggio di chi rappresenta il business
	w.Phases = slices.Insert(w.Phases, pos+1, engine.Phase{Name: phaseBusiness, Category: "todo", Color: w.Phases[pos].Color,
		Description: "Stime e piano sono pronti: chi rappresenta il business sul progetto li recepisce, e con questo il progetto parte.",
		Labels:      map[string]string{"en": "Waiting for the business"}})
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateBusiness }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gateBusiness, Name: "Il referente di business è nominato",
			Condition: "role." + roleBusiness + ": presente", Message: businessMsg})
	}
	ask := engine.Transition{From: []string{planning}, To: phaseBusiness, Label: "Chiedi al business di recepire stime e piano",
		Gates: append(slices.Clone(start.Gates), gateBusiness)}
	if len(start.From) == 1 {
		w.Transitions[at] = ask
	} else {
		// L'avvio partiva anche da altre fasi (una ripresa, per esempio): da quelle resta com'è.
		w.Transitions[at].From = slices.DeleteFunc(slices.Clone(start.From), func(f string) bool { return strings.EqualFold(f, planning) })
		w.Transitions = append(w.Transitions, ask)
	}
	// Sospendere o annullare vale anche da qui, come dalla pianificazione.
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if !t.System && !t.Back && hasFrom(t, planning) && !hasFrom(t, phaseBusiness) && !strings.EqualFold(t.To, phaseBusiness) && !strings.EqualFold(t.To, running) {
			t.From = append(slices.Clone(t.From), phaseBusiness)
		}
	}
	confirm := start.Confirm
	if confirm == "" {
		confirm = engine.ConfirmStart
	}
	w.Transitions = append(w.Transitions,
		engine.Transition{From: []string{phaseBusiness}, To: running, Label: "Il business ha recepito stime e piano: avvia l'esecuzione",
			Roles: []string{roleBusiness}, Gates: slices.Clone(start.Gates), Confirm: confirm, CommentRequired: start.CommentRequired},
		engine.Transition{From: []string{phaseBusiness}, To: planning, Label: "Torna alla pianificazione"})
	return true
}

// ---------------------------------------------------------------------
// Processo del progetto

// refreshProjectDefinition corregge un processo già portato su «Disegno»: dal disegno non si salta all'esecuzione, il
// messaggio del cancello del costo dice anche quando il costo manca e i cancelli e i passaggi aggiunti dopo si
// completano; dice se ha cambiato qualcosa.
func refreshProjectDefinition(w *engine.Workflow, planning, running string) bool {
	// Già applicato: si corregge ciò che la prima stesura del modello lasciava (dal disegno non si salta
	// all'esecuzione; il messaggio del cancello dice anche quando il costo manca).
	changed := false
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if running == "" || !strings.EqualFold(t.To, running) || len(t.From) < 2 {
			continue
		}
		if j := slices.IndexFunc(t.From, func(f string) bool { return strings.EqualFold(f, phaseDesign) }); j >= 0 {
			t.From = slices.Delete(slices.Clone(t.From), j, j+1)
			changed = true
		}
	}
	for i := range w.Gates {
		if g := &w.Gates[i]; g.Key == "costo_nel_budget" && g.Message != costGateMsg && strings.HasPrefix(g.Message, "Il costo pianificato supera") {
			g.Message = costGateMsg
			changed = true
		}
	}
	if partsGate(w, planning, running) {
		changed = true
	}
	if sizeGate(w, planning) {
		changed = true
	}
	if businessStep(w, planning, running) {
		changed = true
	}
	return changed
}

// addProjectDesign aggiunge al processo del progetto la fase «Disegno», i cancelli del coordinatore e del costo nel
// budget, i passaggi relativi e le regole che aprono le valutazioni dei work package.
func addProjectDesign(w *engine.Workflow, planning, running string, wpReviews []ReviewRef) {
	w.Phases = append([]engine.Phase{{Name: phaseDesign, Category: "todo", Color: "#6B7280",
		Description: "Il progetto prende forma: si nomina chi lo coordina, si completa il documento dei requisiti di business e si imposta il disegno.",
		Labels:      map[string]string{"en": "Design"}}}, w.Phases...)
	w.Initial = phaseDesign
	w.Gates = append(w.Gates,
		engine.Gate{Key: "coordinatore", Name: "Chi coordina è nominato",
			Condition: "role." + roleProjectPMO + ": presente oppure role.project_manager: presente",
			Message:   "serve nominare chi coordina il progetto (il PMO di progetto o il project manager) prima di passare alla pianificazione"},
		engine.Gate{Key: "costo_nel_budget", Name: "Il costo pianificato sta nel budget approvato",
			Condition: "planned_cost: <= {approved_budget} oppure budget_status: assente",
			Message:   costGateMsg})
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, planning) }) && strings.EqualFold(t.To, running) {
			t.Gates = append(t.Gates, "costo_nel_budget")
		}
		// Sospendere o annullare vale anche dal disegno.
		if t.To != planning && !strings.EqualFold(t.To, running) && !t.System && slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, planning) }) && !slices.Contains(t.From, phaseDesign) {
			t.From = append(t.From, phaseDesign)
		}
	}
	partsGate(w, planning, running)
	w.Transitions = append(w.Transitions, engine.Transition{From: []string{phaseDesign}, To: planning, Label: "Passa alla pianificazione", Gates: []string{"coordinatore"}})
	sizeGate(w, planning)
	businessStep(w, planning, running)
	// Le valutazioni stanno sul progetto e sui suoi work package, non sulla richiesta: entrando in pianificazione
	// (i work package nati dagli impatti ci sono già) si aprono quelle previste per i work package. Se il processo apre
	// già le sue sul progetto, queste ripeterebbero le stesse domande per ogni applicazione: non si aggiungono.
	if opensReviews(w) {
		wpReviews = nil
	}
	for _, r := range wpReviews {
		w.Rules = withRule(w.Rules, engine.Rule{Key: "dp_valuta_" + r.Key, Name: "Entrando in pianificazione si apre «" + r.Name + "» su ogni applicazione toccata", On: "enter:" + planning,
			Actions: []engine.Action{{Kind: reviews.ActionOpen, Ref: r.Key, When: wpReviewWhen[r.Key]}}})
	}
	w.Rules = withRule(w.Rules, engine.Rule{Key: "dp_registra_in_portafoglio", Name: "Il progetto senza richiesta entra nel portafoglio", On: "enter:" + running,
		Actions: []engine.Action{{Kind: projects.ActionRegisterInPortfolio}}})
}

// opensReviews dice se qualche regola del processo apre una valutazione.
func opensReviews(w *engine.Workflow) bool {
	return slices.ContainsFunc(w.Rules, func(r engine.Rule) bool {
		return slices.ContainsFunc(r.Actions, func(a engine.Action) bool { return a.Kind == reviews.ActionOpen })
	})
}

// ProjectDefinition porta il processo del progetto a partire da «Disegno»: si nomina chi coordina, poi si
// pianifica, e l'esecuzione parte solo se il costo pianificato sta nel budget approvato della richiesta.
func ProjectDefinition(w *engine.Workflow, wpReviews []ReviewRef) (bool, error) {
	var planning, running string
	for _, p := range w.Phases {
		if p.OffPath {
			continue
		}
		switch engine.ResolveMeaning(p.Meaning, p.Name) {
		case engine.MeaningPlanning:
			planning = p.Name
		case engine.MeaningExecution:
			running = p.Name
		}
	}
	if slices.ContainsFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, phaseDesign) }) {
		return refreshProjectDefinition(w, planning, running), nil
	}
	if planning == "" || running == "" {
		return false, errors.New("il processo non ha le fasi di pianificazione e di esecuzione")
	}
	addProjectDesign(w, planning, running, wpReviews)
	return true, nil
}
