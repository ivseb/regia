package process

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
)

// FixedPhases dice quali fasi di un tipo il programma cerca per nome (lo stato di un'autorizzazione, l'esito
// di un deliverable): rinominarle o toglierle spegnerebbe quelle funzioni senza dirlo a nessuno.
func (s *Service) FixedPhases(typeKey string, names ...string) {
	r := &s.Editor
	r.Mu.Lock()
	defer r.Mu.Unlock()
	if r.Fixed == nil {
		r.Fixed = map[string][]string{}
	}
	r.Fixed[typeKey] = append(r.Fixed[typeKey], names...)
}

// FixedPhasesOf elenca le fasi del tipo che non si rinominano e non si tolgono.
func (s *Service) FixedPhasesOf(typeKey string) []string {
	s.Editor.Mu.RLock()
	defer s.Editor.Mu.RUnlock()
	return append([]string{}, s.Editor.Fixed[typeKey]...)
}

// requireFixedPhases rifiuta di rinominare o togliere una fase che il programma cerca per nome.
func (s *Service) requireFixedPhases(typeKey string, phases map[string]string) error {
	for _, name := range s.FixedPhasesOf(typeKey) {
		if to, moved := phases[strings.ToLower(name)]; moved && !strings.EqualFold(to, name) {
			return core.InvalidParam("validation.process.fixed_phase", "phase_map", "phase", name,
				"la fase «%s» la usa il programma: non si rinomina e non si toglie", name)
		}
	}
	return nil
}

// fixedPhaseProblems avvisa chi scrive il processo a mano, o lo importa, che manca una fase che oggi c'è e
// che il programma cerca per nome.
func (s *Service) fixedPhaseProblems(ctx context.Context, tx pgx.Tx, typeID string, w *core.Workflow) ([]core.Problem, error) {
	t, err := core.LoadTypeByID(ctx, tx, typeID)
	if err != nil {
		return nil, err
	}
	var out []core.Problem
	for _, name := range s.FixedPhasesOf(t.Key) {
		_, today := core.FindState(t.States, name)
		if today && !slices.ContainsFunc(w.Phases, func(p core.Phase) bool { return strings.EqualFold(p.Name, name) }) {
			out = append(out, core.Problem{Level: "warning", Path: "phases",
				Msg: fmt.Sprintf("manca la fase %q, che il programma cerca per nome: le funzioni che la usano si fermano", name)})
		}
	}
	return out, nil
}

// keepMeanings conserva il significato delle fasi rinominate. Molte fasi non lo dichiarano perché si ricava
// dal nome: con un nome nuovo il programma non le riconoscerebbe più.
func keepMeanings(states []core.State, w *core.Workflow, phases map[string]string) {
	has := func(m string) bool {
		return slices.ContainsFunc(w.Phases, func(p core.Phase) bool {
			return !p.OffPath && core.ResolveMeaning(p.Meaning, p.Name) == m
		})
	}
	for _, st := range states {
		to, moved := phases[strings.ToLower(st.Name)]
		if !moved || st.OffPath || st.Meaning == "" || has(st.Meaning) {
			continue
		}
		if _, taken := core.FindState(states, to); taken {
			continue // la fase è stata tolta: quella che ne prende il posto resta ciò che era
		}
		for i := range w.Phases {
			if p := &w.Phases[i]; strings.EqualFold(p.Name, to) && p.Meaning == "" {
				p.Meaning = st.Meaning
			}
		}
	}
}

// checkRenames prepara la bozza di chi ha rinominato o tolto delle fasi.
func (s *Service) checkRenames(ctx context.Context, tx pgx.Tx, typeID string, w *core.Workflow, phases map[string]string) error {
	if len(phases) == 0 {
		return nil
	}
	t, err := core.LoadTypeByID(ctx, tx, typeID)
	if err != nil {
		return err
	}
	if err := s.requireFixedPhases(t.Key, phases); err != nil {
		return err
	}
	keepMeanings(t.States, w, phases)
	return nil
}
