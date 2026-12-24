package lifecycle

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/platform/sqlval"
)

// Richieste da far avanzare («Da fare»): le fasi del processo in cui la
// prossima mossa è di una persona e non arriva da sola. Il tipo della fase dice quale mossa:
//
//	take      la richiesta è stata inviata e aspetta chi la prenda in carico («Prendi in carico»)
//	approval  il passaggio successivo apre l'approvazione: va chiesta quando i controlli sono superati
//	start     l'approvazione è arrivata: si avvia l'esecuzione
//	resubmit  la richiesta è tornata alla fase iniziale e il richiedente deve correggerla e rinviarla
//
// I nomi delle fasi non contano: la mossa si riconosce dalla forma del processo (approvazioni, passaggi
// di sistema, fase iniziale). L'unica eccezione è «Prendi in carico», riconosciuto dall'etichetta come in
// work/take_ownership.go.

const (
	// AdvanceTake: la richiesta è stata inviata e aspetta chi la prenda in carico.
	AdvanceTake = "take"
	// AdvanceApproval: il passo successivo apre l'approvazione, da chiedere quando i controlli sono superati.
	AdvanceApproval = "approval"
	// AdvanceStart: l'approvazione è arrivata e si può avviare l'esecuzione.
	AdvanceStart = "start"
	// AdvanceResubmit: la richiesta è tornata alla fase iniziale e chi l'ha aperta deve correggerla e rinviarla.
	AdvanceResubmit = "resubmit"
)

// AdvanceStep è un passaggio in avanti che l'attore può fare, con i ruoli che lo permettono.
type AdvanceStep struct {
	TransitionView
	Roles    []string `json:"-"`
	Approval bool     `json:"-"`
	Take     bool     `json:"-"`
}

// isTake: il passaggio con cui si prende in carico la richiesta inviata.
// Riconosciuto dall'etichetta «Prendi in carico» o dal passaggio da una fase «inviata» a una «presa in carico»
// (per significato; i nomi di oggi valgono come ripiego).
func isTake(t core.Transition, states []core.State) bool {
	if strings.EqualFold(strings.TrimSpace(t.Label), "Prendi in carico") {
		return true
	}
	if len(t.From) != 1 {
		return false
	}
	return IsTakeStep(t.From[0], t.To, states)
}

// IsTakeStep dice se il passaggio da una fase all'altra è la presa in carico: da «inviata» a «presa in carico».
func IsTakeStep(from, to string, states []core.State) bool {
	mf, mt := core.MeaningOf(states, from), core.MeaningOf(states, to)
	if mf == "" {
		mf = core.ResolveMeaning("", from)
	}
	if mt == "" {
		mt = core.ResolveMeaning("", to)
	}
	return mf == core.MeaningSent && mt == core.MeaningTakenInCharge
}

// markStartAfterApproval segna le fasi in cui il motore porta la richiesta approvata (passaggio di sistema
// in avanti, verso una fase non conclusa): lì si aspetta che qualcuno avvii il lavoro.
func markStartAfterApproval(w *core.Workflow, states []core.State, approvalPhases map[string]bool, set func(phase, kind string)) {
	for _, t := range w.Transitions {
		if !t.System {
			continue
		}
		for _, f := range t.From {
			if !approvalPhases[strings.ToLower(f)] {
				continue
			}
			from, ok := core.FindState(states, f)
			to, ok2 := core.FindState(states, t.To)
			if !ok || !ok2 || to.Category == "done" || to.Category == "cancelled" || to.OffPath {
				continue
			}
			if movesForward(states, from, t.To) {
				set(t.To, AdvanceStart)
			}
		}
	}
}

// advancePhases: fase (in minuscolo) → tipo di mossa.
func advancePhases(w *core.Workflow, states []core.State) map[string]string {
	out := map[string]string{}
	set := func(phase, kind string) {
		k := strings.ToLower(phase)
		if phase != "" && phase != "*" && out[k] == "" {
			out[k] = kind
		}
	}
	initial := w.Initial
	if initial == "" && len(states) > 0 {
		initial = states[0].Name
	}
	set(initial, AdvanceResubmit)
	approvalPhases := map[string]bool{}
	for _, t := range w.Transitions {
		if t.System {
			continue
		}
		if t.Approval != "" {
			approvalPhases[strings.ToLower(t.To)] = true
			for _, f := range t.From {
				set(f, AdvanceApproval)
			}
		}
		if isTake(t, states) {
			for _, f := range t.From {
				set(f, AdvanceTake)
			}
		}
	}
	markStartAfterApproval(w, states, approvalPhases, set)
	return out
}

// AdvancePhasesOf restituisce le fasi da far avanzare del processo di un tipo (versione indicata o
// quella in vigore): fase in minuscolo → tipo di mossa.
func (s *Service) AdvancePhasesOf(ctx context.Context, tx pgx.Tx, typeID string, versionID *string) (map[string]string, error) {
	t, err := core.LoadTypeByID(ctx, tx, typeID)
	if err != nil {
		return nil, err
	}
	w, states := t.Workflow, t.States
	if versionID != nil && *versionID != "" && (t.Process == nil || t.Process.VersionID != *versionID) {
		if w, err = core.LoadVersion(ctx, tx, *versionID); err != nil {
			return nil, err
		}
		states = core.PhaseStates(w, t.Options)
	}
	return advancePhases(w, states), nil
}

// AdvanceKind è il tipo di mossa della fase attuale dell'elemento ("" = nessuna).
func (s *Service) AdvanceKind(ctx context.Context, tx pgx.Tx, el *core.Element) (string, error) {
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return "", err
	}
	from, ok := core.FindStateByID(fl.States, sqlval.Deref(el.StateID))
	if !ok {
		return "", nil
	}
	return advancePhases(fl.W, fl.States)[strings.ToLower(from.Name)], nil
}

// ForwardSteps elenca i passaggi in avanti che l'attore può fare (con i suoi ruoli, senza forzature
// dell'amministratore), esclusi quelli che chiudono o annullano l'elemento.
func (s *Service) ForwardSteps(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) ([]AdvanceStep, error) {
	views, err := s.Available(ctx, tx, actor, el)
	if err != nil {
		return nil, err
	}
	return s.forwardOf(ctx, tx, el, views)
}

// forwardOf tiene i passaggi in avanti, esclusi quelli che chiudono o annullano l'elemento, con i ruoli che li permettono.
func (s *Service) forwardOf(ctx context.Context, tx pgx.Tx, el *core.Element, views []TransitionView) ([]AdvanceStep, error) {
	fl, err := s.FlowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	from, ok := core.FindStateByID(fl.States, sqlval.Deref(el.StateID))
	if !ok {
		return nil, nil
	}
	var out []AdvanceStep
	for _, v := range views {
		if !v.Forward {
			continue
		}
		if target, ok := core.FindState(fl.States, v.To); ok && (target.Category == "done" || target.Category == "cancelled") {
			continue
		}
		st := AdvanceStep{TransitionView: v}
		for _, t := range fl.W.Transitions {
			if !t.System && strings.EqualFold(t.To, v.To) && t.StartsFrom(from) {
				st.Roles, st.Approval, st.Take = t.Roles, t.Approval != "", isTake(t, fl.States)
				break
			}
		}
		out = append(out, st)
	}
	return out, nil
}

// NextStep è la mossa «da fare» dell'attore sull'elemento: nil se la fase non ne chiede una o se
// l'attore non la può fare. Per l'approvazione vale il passaggio con i controlli superati; se sono
// tutti bloccati, il primo bloccato: la richiesta ferma compare lo stesso, con il motivo e il rimedio
// (per esempio il budget da far preparare alla finanza), invece di non comparire a nessuno.
func (s *Service) NextStep(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (string, *AdvanceStep, error) {
	kind, err := s.AdvanceKind(ctx, tx, el)
	if err != nil || kind == "" {
		return "", nil, err
	}
	steps, err := s.ForwardSteps(ctx, tx, actor, el)
	if err != nil {
		return "", nil, err
	}
	if st := pickStep(kind, steps); st != nil {
		return kind, st, nil
	}
	return "", nil, nil
}

// NextStepForced è la stessa mossa quando spetta a un ruolo che chi amministra non ha, ma che può fare d'ufficio con la
// motivazione. Serve a chi cerca le richieste che nessun altro può muovere.
func (s *Service) NextStepForced(ctx context.Context, tx pgx.Tx, actor core.Actor, el *core.Element) (string, *AdvanceStep, error) {
	kind, err := s.AdvanceKind(ctx, tx, el)
	if err != nil || kind == "" {
		return "", nil, err
	}
	held, err := s.Reserved(ctx, tx, actor, el)
	if err != nil {
		return "", nil, err
	}
	steps, err := s.forwardOf(ctx, tx, el, slices.DeleteFunc(held, func(v TransitionView) bool { return !v.Override }))
	if err != nil {
		return "", nil, err
	}
	if st := pickStep(kind, steps); st != nil {
		return kind, st, nil
	}
	return "", nil, nil
}

// pickStep sceglie fra i passaggi quello che corrisponde alla mossa della fase.
func pickStep(kind string, steps []AdvanceStep) *AdvanceStep {
	var blocked *AdvanceStep
	for i := range steps {
		st := &steps[i]
		switch kind {
		case AdvanceTake:
			if !st.Take {
				continue
			}
		case AdvanceApproval:
			if !st.Approval {
				continue
			}
			if len(st.Blocked) > 0 {
				if blocked == nil {
					blocked = st
				}
				continue
			}
		}
		return st
	}
	return blocked
}
