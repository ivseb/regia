package facts

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/fields"
)

// MissingForPhase elenca i nomi dei campi obbligatori (e visibili) ancora vuoti per entrare
// nella fase indicata: è il gate implicito dei campi personalizzati.
func (s *Service) MissingForPhase(ctx context.Context, tx pgx.Tx, el *core.Element, states []core.State, target core.State, lf *LazyFacts) ([]string, error) {
	defs, err := lf.fieldDefs(ctx, tx)
	if err != nil {
		return nil, err
	}
	var out []string
	var facts core.Facts
	for _, d := range defs {
		if !d.RequiredIn(states, target.Name) || !fields.IsEmptyValue(el.Fields[d.Key]) {
			continue
		}
		if d.VisibleWhen != "" {
			if facts == nil {
				f, err := lf.Get(ctx, tx)
				if err != nil {
					return nil, err
				}
				facts = fields.FactsInPhase(f, target)
			}
			if !d.VisibleWith(facts) {
				continue
			}
		}
		out = append(out, d.Name)
	}
	return out, nil
}
