package demandproject

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/projects"
	"regia/internal/modules/reviews"
)

// phaseStyle: il percorso principale della richiesta nel nuovo modello.
type phaseStyle struct {
	name, en, desc, color, category, meaning string
}

var requestPath = []phaseStyle{
	{phaseDraft, "Draft", "La richiesta si prepara: chi la apre può ancora modificarla.", "#6B7280", "todo", engine.MeaningDraft},
	{phaseCandidate, "Candidate", "La richiesta è stata inviata e aspetta chi la prenda in carico.", "#6B7280", "todo", engine.MeaningSent},
	{phaseTuning, "Being refined", "Chi la segue la mette a punto con il richiedente: stima di massima, budget richiesto, sponsor.", "#0B6E8E", "in_progress", engine.MeaningAssessment},
	{phaseBudget, "Budget review", "Lo sponsor e gli organi previsti dalle soglie verificano il budget e decidono se la richiesta entra in portafoglio.", "#9A5200", "in_progress", engine.MeaningApproval},
	{phasePortfolio, "In portfolio", "Approvata e in portafoglio: da qui nasce il progetto.", "#0B7A5E", "in_progress", engine.MeaningApproved},
	{phaseRunning, "In progress", "Il progetto è partito: la richiesta lo segue.", "#3A7A1C", "in_progress", engine.MeaningExecution},
}

// pathMeanings dà le fasi del percorso principale per significato e il nome della fase di chiusura attuale.
func pathMeanings(w *engine.Workflow) (map[string]string, string) {
	byMeaning := map[string]string{}
	oldClosed := ""
	for _, p := range w.Phases {
		if p.OffPath {
			continue
		}
		if m := engine.ResolveMeaning(p.Meaning, p.Name); m != "" && byMeaning[m] == "" {
			byMeaning[m] = p.Name
		}
		if p.Category == "done" {
			oldClosed = p.Name
		}
	}
	return byMeaning, oldClosed
}

// phaseRenames dà la corrispondenza dal vecchio nome di fase al nuovo; Triage, Valutazione e Prioritizzazione diventano una fase sola.
func phaseRenames(byMeaning map[string]string, oldClosed string) map[string]string {
	rename := map[string]string{
		byMeaning[engine.MeaningDraft]:      phaseDraft,
		byMeaning[engine.MeaningSent]:       phaseCandidate,
		byMeaning[engine.MeaningAssessment]: phaseTuning,
		byMeaning[engine.MeaningApproval]:   phaseBudget,
		byMeaning[engine.MeaningApproved]:   phasePortfolio,
		byMeaning[engine.MeaningExecution]:  phaseRunning,
		oldClosed:                           "Chiusa",
	}
	for _, m := range []string{engine.MeaningTakenInCharge, engine.MeaningPriority} {
		if n := byMeaning[m]; n != "" {
			rename[n] = phaseTuning
		}
	}
	return rename
}

// requestPhases costruisce le fasi del nuovo percorso: quelle del percorso, la chiusura già esistente e le fuori percorso
// del processo, con «Rimandata» aggiunta se manca.
func requestPhases(w *engine.Workflow, old map[string]engine.Phase, byMeaning map[string]string, oldClosed string) []engine.Phase {
	phases := make([]engine.Phase, 0, len(w.Phases)+1)
	for _, st := range requestPath {
		p := engine.Phase{Name: st.name, Category: st.category, Color: st.color, Description: st.desc, Meaning: st.meaning,
			Labels: map[string]string{"en": st.en}}
		if st.name == phaseDraft {
			p.Description = old[byMeaning[engine.MeaningDraft]].Description
			if p.Description == "" {
				p.Description = st.desc
			}
		}
		phases = append(phases, p)
	}
	closed := old[oldClosed]
	closed.Name = "Chiusa"
	closed.Meaning = ""
	if closed.Labels == nil {
		closed.Labels = map[string]string{"en": "Closed"}
	}
	phases = append(phases, closed)
	hasDeferred := false
	for _, p := range w.Phases {
		if !p.OffPath {
			continue
		}
		hasDeferred = hasDeferred || strings.EqualFold(p.Name, phaseDeferred)
		phases = append(phases, p)
	}
	if !hasDeferred {
		phases = append(phases, engine.Phase{Name: phaseDeferred, Category: "todo", Color: "#B45309", OffPath: true,
			Description: "Rimandata all'anno dopo: la richiesta resta, ma non entra nel portafoglio di quest'anno.",
			Labels:      map[string]string{"en": "Postponed"}})
	}
	return phases
}

// requestTransitions riscrive i passaggi sulle nuove fasi: toglie quelli di fasi cadute, unisce quelli tra fasi unite
// passando i loro cancelli alla verifica del budget e aggiunge «Rimanda all'anno dopo» e il ritorno alla messa a punto.
func requestTransitions(w *engine.Workflow, rename map[string]string, dropped map[string]bool) []engine.Transition {
	mapName := func(n string) (string, bool) {
		if n == "*" {
			return n, true
		}
		if dropped[n] {
			return "", false
		}
		if to, ok := rename[n]; ok {
			return to, true
		}
		return n, true
	}
	var trs []engine.Transition
	var merged []string // cancelli dei passaggi che, con le fasi unite, non portano più da nessuna parte
	for _, t := range w.Transitions {
		to, ok := mapName(t.To)
		if !ok {
			continue
		}
		var from []string
		for _, f := range t.From {
			if nf, ok := mapName(f); ok && !slices.Contains(from, nf) {
				from = append(from, nf)
			}
		}
		if len(from) == 0 {
			continue
		}
		t.To = to
		if i := slices.Index(from, to); i >= 0 && to != "*" {
			// Il passaggio tra due fasi unite («Avvia la valutazione», «Passa alla prioritizzazione»): non c'è più,
			// i suoi cancelli passano al passaggio che chiede la verifica del budget.
			from = slices.Delete(slices.Clone(from), i, i+1)
			if len(from) == 0 {
				for _, g := range t.Gates {
					if !slices.Contains(merged, g) {
						merged = append(merged, g)
					}
				}
				continue
			}
		}
		t.From = from
		if t.To == phaseBudget && t.Label == "Chiedi l'approvazione" {
			t.Label = "Chiedi la verifica del budget"
		}
		trs = append(trs, t)
	}
	return completeRequestTransitions(w.Gates, trs, merged)
}

// completeRequestTransitions fa partire la verifica del budget dalla messa a punto, con i cancelli che già c'erano e quelli dei passaggi uniti, e aggiunge «Rimanda all'anno dopo» e il ritorno alla messa a punto se mancano.
func completeRequestTransitions(gates []engine.Gate, trs []engine.Transition, merged []string) []engine.Transition {
	// Il passaggio che chiede la verifica del budget si fa dalla messa a punto, con i cancelli che già c'erano.
	for i := range trs {
		t := &trs[i]
		if t.To != phaseBudget || t.Approval == "" || t.System {
			continue
		}
		t.From = []string{phaseTuning}
		t.Gates = mergeGates(gates, merged, t.Gates)
	}
	// Rimandata all'anno dopo, e il ritorno alla messa a punto.
	hasPostpone := false
	for _, t := range trs {
		hasPostpone = hasPostpone || strings.EqualFold(t.To, phaseDeferred)
	}
	if !hasPostpone {
		trs = append(trs,
			engine.Transition{From: []string{phaseCandidate, phaseTuning, phasePortfolio}, To: phaseDeferred, Label: "Rimanda all'anno dopo",
				Roles: []string{"demand_manager", "pmo", "sponsor"}, CommentRequired: true},
			engine.Transition{From: []string{phaseDeferred}, To: phaseTuning, Label: "Rimetti a punto", Roles: []string{"demand_manager", "pmo"}})
	}
	return trs
}

// requestRules fa seguire agli eventi di fase i nuovi nomi, lascia cadere le regole che citano una fase caduta e aggiunge le regole che legano richiesta e progetto.
func requestRules(old []engine.Rule, rename map[string]string, dropped map[string]bool) []engine.Rule {
	var rules []engine.Rule
	for _, r := range old {
		on, keep := renameEvent(r.On, rename, dropped)
		if !keep {
			continue
		}
		r.On = on
		rules = append(rules, r)
	}
	return withRule(rules,
		engine.Rule{Key: "dp_crea_progetto", Name: "Dall'ingresso in portafoglio nasce il progetto", On: "enter:" + phasePortfolio,
			Actions: []engine.Action{{Kind: projects.ActionCreateProject}}},
		engine.Rule{Key: "dp_segue_progetto", Name: "La richiesta segue il progetto che parte", On: "linked:enter:meaning:" + engine.MeaningExecution,
			Actions: []engine.Action{{Kind: engine.ActionSetPhase, Params: map[string]string{"phase": phaseRunning}}}},
		engine.Rule{Key: "dp_chiude_con_progetto", Name: "La richiesta si chiude con il progetto", On: "linked:enter:category:done",
			Actions: []engine.Action{{Kind: engine.ActionSetPhase, Params: map[string]string{"phase": "Chiusa"}}}},
	)
}

// RequestDefinition porta il processo della richiesta sul percorso «Bozza → Candidata → In messa a punto →
// Verifica del budget → In portafoglio → In esecuzione → Chiusa», con «Respinta», «Ritirata», «Rimandata» e
// «Sospesa» fuori percorso. Parte dal processo corrente: ruoli dei passaggi, cancelli e regole che hanno ancora
// senso restano, con i nomi delle fasi adattati; le fasi si riconoscono dal significato, non dal nome. Dice se
// ha cambiato qualcosa (un processo già nel nuovo percorso non cambia).
func RequestDefinition(w *engine.Workflow) (bool, error) {
	byMeaning, oldClosed := pathMeanings(w)
	if byMeaning[engine.MeaningApproved] != "" && strings.EqualFold(byMeaning[engine.MeaningApproved], phasePortfolio) &&
		strings.EqualFold(byMeaning[engine.MeaningApproval], phaseBudget) {
		// Già applicato: si aggiunge solo ciò che il modello ha preso dopo.
		follow, period, closes, back := followProjectGate(w), periodGate(w), closeWithProjectGate(w), cancelledProjectStep(w)
		return follow || period || closes || back, nil
	}
	for _, m := range []string{engine.MeaningDraft, engine.MeaningSent, engine.MeaningAssessment, engine.MeaningApproval, engine.MeaningApproved, engine.MeaningExecution} {
		if byMeaning[m] == "" {
			return false, fmt.Errorf("il processo non ha una fase con significato «%s»", m)
		}
	}
	if oldClosed == "" {
		return false, errors.New("il processo non ha una fase di chiusura (categoria «done»)")
	}
	rename := phaseRenames(byMeaning, oldClosed)
	old := map[string]engine.Phase{}
	for _, p := range w.Phases {
		old[p.Name] = p
	}
	// Fasi del percorso principale senza significato né rinomina (aggiunte dall'organizzazione): il modello non
	// sa dove metterle. Si lasciano fuori dal nuovo percorso e i loro passaggi cadono.
	dropped := map[string]bool{}
	for _, p := range w.Phases {
		if _, ok := rename[p.Name]; !ok && !p.OffPath {
			dropped[p.Name] = true
		}
	}

	phases := requestPhases(w, old, byMeaning, oldClosed)

	trs := requestTransitions(w, rename, dropped)
	w.Phases, w.Transitions = phases, trs
	w.Initial = phaseDraft
	stripTechnicalReviews(w)

	w.Rules = requestRules(w.Rules, rename, dropped)
	followProjectGate(w)
	periodGate(w)
	closeWithProjectGate(w)
	cancelledProjectStep(w)
	return true, nil
}

// cancelledProjectStep: annullato il progetto, la richiesta non resta appesa. Torna a chi governa la domanda in una
// fase fuori percorso, da cui si chiude oppure si rimette in portafoglio: rientrando in portafoglio nasce un progetto
// nuovo (il progetto annullato resta tra i collegamenti della richiesta). Chi può fare i due passaggi è scritto nel
// processo: sono gli stessi ruoli che già rimandano la richiesta all'anno dopo, e l'organizzazione li cambia dall'editor.
func cancelledProjectStep(w *engine.Workflow) bool {
	changed := false
	if !slices.ContainsFunc(w.Phases, func(p engine.Phase) bool { return strings.EqualFold(p.Name, phaseCancelled) }) {
		w.Phases = append(w.Phases, engine.Phase{Name: phaseCancelled, Category: "todo", Color: "#B45309", OffPath: true,
			Description: "Il progetto della richiesta è stato annullato: chi governa la domanda decide se chiuderla o rimetterla in portafoglio per un nuovo progetto.",
			Labels:      map[string]string{"en": "Project cancelled"}})
		changed = true
	}
	// I ruoli: quelli del passaggio che rimanda la richiesta, se c'è; altrimenti chi governa la domanda.
	roles := []string{"demand_manager", "pmo"}
	for _, t := range w.Transitions {
		if strings.EqualFold(t.To, phaseDeferred) && len(t.Roles) > 0 {
			roles = slices.DeleteFunc(slices.Clone(t.Roles), func(r string) bool { return r == "sponsor" })
			break
		}
	}
	// Il passaggio che porta qui lo fa la regola quando il progetto viene annullato. Esiste anche a mano, per chi
	// governa la domanda, solo finché la richiesta ha un progetto annullato e nessuno aperto (la condizione lo
	// nasconde negli altri casi): serve alle richieste rimaste ferme prima che la regola ci fosse. Parte dal
	// portafoglio, dall'esecuzione e dalle fasi aperte fuori percorso in cui una richiesta può essere stata messa da parte.
	if !slices.ContainsFunc(w.Transitions, func(t engine.Transition) bool { return strings.EqualFold(t.To, phaseCancelled) }) {
		from := []string{phasePortfolio, phaseRunning}
		for _, p := range w.Phases {
			if p.OffPath && p.Category != "done" && p.Category != "cancelled" && !strings.EqualFold(p.Name, phaseCancelled) {
				from = append(from, p.Name)
			}
		}
		w.Transitions = append(w.Transitions, engine.Transition{From: from, To: phaseCancelled,
			Label: "Riporta la richiesta: il progetto è annullato", Roles: slices.Clone(roles),
			When: projects.FactOpenProjects + ": <1 " + projects.FactCancelledProjects + ": >0"})
		changed = true
	}
	for _, to := range []struct{ phase, label string }{{phaseClosed, "Chiudi la richiesta"}, {phasePortfolio, "Rimetti in portafoglio"}} {
		if slices.ContainsFunc(w.Transitions, func(t engine.Transition) bool {
			return strings.EqualFold(t.To, to.phase) && hasFrom(&t, phaseCancelled)
		}) {
			continue
		}
		w.Transitions = append(w.Transitions, engine.Transition{From: []string{phaseCancelled}, To: to.phase, Label: to.label,
			Roles: slices.Clone(roles), CommentRequired: true})
		changed = true
	}
	if !slices.ContainsFunc(w.Rules, func(r engine.Rule) bool { return r.Key == ruleCancelled }) {
		w.Rules = append(w.Rules, engine.Rule{Key: ruleCancelled, Name: "Annullato il progetto, la richiesta torna a chi governa la domanda",
			On:      "linked:enter:category:cancelled",
			Actions: []engine.Action{{Kind: engine.ActionSetPhase, Params: map[string]string{"phase": phaseCancelled}}}})
		changed = true
	}
	return changed
}

// closeWithProjectGate: anche la chiusura segue il progetto. Il passaggio a mano resta (chi amministra può farlo
// d'ufficio), ma finché un progetto della richiesta è aperto il cancello dice che si chiude con lui.
func closeWithProjectGate(w *engine.Workflow) bool {
	changed := false
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateClosed }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gateClosed, Name: "Il progetto è chiuso",
			Condition: projects.FactOpenProjects + ": <1", Message: closedMsg})
		changed = true
	}
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if t.System || !strings.EqualFold(t.To, phaseClosed) || slices.Contains(t.Gates, gateClosed) ||
			!slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, phaseRunning) }) {
			continue
		}
		t.Gates = append(t.Gates, gateClosed)
		changed = true
	}
	return changed
}

// periodMsg: cosa manca e dove si scrive.
const periodMsg = "Manca la stima di massima nel tempo: indica nei dati della richiesta da quale a quale trimestre ci si aspetta il lavoro"

// periodGate: prima della verifica del budget la richiesta dice anche quando. Il progetto che nasce eredita quel
// periodo come finestra di partenza, e la roadmap lo mostra da subito.
func periodGate(w *engine.Workflow) bool {
	changed := false
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gatePeriod }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gatePeriod, Name: "La stima di massima nel tempo c'è",
			Condition: demand.FactPeriodStart + ": presente", Message: periodMsg})
		changed = true
	}
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if t.System || !strings.EqualFold(t.To, phaseBudget) || slices.Contains(t.Gates, gatePeriod) ||
			!slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, phaseTuning) }) {
			continue
		}
		t.Gates = append(t.Gates, gatePeriod)
		changed = true
	}
	return changed
}

// followProjectGate: la richiesta in portafoglio va in esecuzione insieme al suo progetto. Il passaggio a mano
// resta (chi amministra può farlo d'ufficio), ma il cancello dice che è il progetto a portarla avanti.
func followProjectGate(w *engine.Workflow) bool {
	changed := false
	if !slices.ContainsFunc(w.Gates, func(g engine.Gate) bool { return g.Key == gateStarted }) {
		w.Gates = append(w.Gates, engine.Gate{Key: gateStarted, Name: "Il progetto è partito",
			Condition: projects.FactStartedProjects + ": >= 1", Message: startedMsg})
		changed = true
	}
	for i := range w.Transitions {
		t := &w.Transitions[i]
		if t.System || !strings.EqualFold(t.To, phaseRunning) || slices.Contains(t.Gates, gateStarted) ||
			!slices.ContainsFunc(t.From, func(f string) bool { return strings.EqualFold(f, phasePortfolio) }) {
			continue
		}
		t.Gates = append(t.Gates, gateStarted)
		changed = true
	}
	return changed
}

// stripTechnicalReviews toglie dalla richiesta ciò che chiede valutazioni tecniche: sulla richiesta restano il
// bisogno, la stima manageriale e i macroimpatti; le valutazioni stanno sul progetto e sui suoi work package. Il
// modello snello lo fa già per le organizzazioni che lo hanno applicato; qui vale per tutte.
func stripTechnicalReviews(w *engine.Workflow) {
	var gone []string
	w.Gates = slices.DeleteFunc(w.Gates, func(g engine.Gate) bool {
		if g.Key == "analisi_tecnica" || strings.Contains(g.Condition, "_assessments") || strings.Contains(g.Condition, "assessments_") || strings.Contains(g.Condition, "impacts_to_estimate") {
			gone = append(gone, g.Key)
			return true
		}
		return false
	})
	for i := range w.Transitions {
		t := &w.Transitions[i]
		t.Gates = slices.DeleteFunc(t.Gates, func(k string) bool { return slices.Contains(gone, k) })
		if len(t.Gates) == 0 {
			t.Gates = nil
		}
	}
	w.Rules = slices.DeleteFunc(w.Rules, func(r engine.Rule) bool {
		return slices.ContainsFunc(r.Actions, func(a engine.Action) bool { return a.Kind == reviews.ActionOpen })
	})
}

// renameEvent riscrive un evento di fase («enter:Triage») con il nuovo nome; keep è falso se la fase è caduta.
func renameEvent(on string, rename map[string]string, dropped map[string]bool) (string, bool) {
	for _, ev := range []string{"enter:", "exit:"} {
		if n, ok := strings.CutPrefix(on, ev); ok {
			if dropped[n] {
				return on, false
			}
			if to, ok := rename[n]; ok {
				return ev + to, true
			}
		}
	}
	return on, true
}

// mergeGates: i cancelli del passaggio, con quelli dei passaggi che sono caduti; solo quelli che esistono, senza ripetizioni.
func mergeGates(gates []engine.Gate, lists ...[]string) []string {
	var out []string
	for _, l := range lists {
		for _, k := range l {
			if slices.ContainsFunc(gates, func(g engine.Gate) bool { return g.Key == k }) && !slices.Contains(out, k) {
				out = append(out, k)
			}
		}
	}
	return out
}
