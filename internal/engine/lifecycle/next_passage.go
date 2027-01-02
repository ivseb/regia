package lifecycle

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/facts"
	"regia/internal/engine/fields"
	"regia/internal/platform/sqlval"
)

// Passage è il prossimo passaggio in avanti sul percorso, con l'esito dei controlli per com'è l'elemento adesso.
type Passage struct {
	Transition core.Transition
	Gates      []facts.GateResult
}

// NextPassage cerca il passaggio che porta alla fase successiva più vicina; nil se dalla fase attuale non si va avanti (fuori
// percorso, ultima fase). Non dipende da chi guarda, come invece NextStep: dice che cosa manca al lavoro, non che cosa può
// fare una persona.
func (s *Service) NextPassage(ctx context.Context, tx pgx.Tx, el *core.Element, fl *core.Flow) (*Passage, error) {
	from, ok := core.FindStateByID(fl.States, sqlval.Deref(el.StateID))
	if !ok || fl.W == nil {
		return nil, nil
	}
	ctx = core.WithFactKeys(ctx, passageFacts(fl.W, from))
	lf := &facts.LazyFacts{S: s.factsService, El: el}
	at := fields.MainPathIndex(fl.States, from.Name)
	var next *core.Transition
	nearest := -1
	for _, tr := range fl.W.Transitions {
		to := fields.MainPathIndex(fl.States, tr.To)
		if at < 0 || tr.Back || !tr.StartsFrom(from) || to <= at || (nearest >= 0 && to >= nearest) {
			continue
		}
		if tr.When != "" {
			f, err := lf.Get(ctx, tx)
			if err != nil {
				return nil, err
			}
			if !fl.W.Cond(tr.When).Eval(f) {
				continue
			}
		}
		next, nearest = &tr, to
	}
	if next == nil {
		return nil, nil
	}
	gates, err := s.CheckGates(ctx, tx, el, fl.W, *next, lf)
	if err != nil {
		return nil, err
	}
	return &Passage{Transition: *next, Gates: gates}, nil
}

// passageFacts raccoglie i fatti citati dai passaggi che partono da una fase: gli altri non servono e non si leggono.
func passageFacts(w *core.Workflow, from core.State) []string {
	keys := []string{}
	for _, tr := range w.Transitions {
		if !tr.StartsFrom(from) {
			continue
		}
		if tr.When != "" {
			keys = append(keys, w.Cond(tr.When).Keys()...)
		}
		for _, k := range tr.Gates {
			if g, ok := w.Gate(k); ok && g.Condition != "" {
				keys = append(keys, w.Cond(g.Condition).Keys()...)
			}
		}
	}
	return keys
}
