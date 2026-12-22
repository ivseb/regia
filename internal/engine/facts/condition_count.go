package facts

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
)

// MaxCountElements è quanti elementi si valutano per il conteggio di una condizione: oltre,
// il risultato dice «almeno» (Truncated) senza far attendere chi sta scrivendo la condizione.
const MaxCountElements = 300

// ConditionItem è un elemento che soddisfa una condizione, per l'anteprima in parole.
type ConditionItem struct {
	Key   string `json:"key"`
	Title string `json:"title"`
}

// ConditionCount dice quanti elementi di un tipo soddisfano oggi una condizione.
type ConditionCount struct {
	OK        bool            `json:"ok"`
	Error     string          `json:"error,omitempty"`
	Matched   int             `json:"matched"`
	Total     int             `json:"total"`
	Truncated bool            `json:"truncated,omitempty"`
	Items     []ConditionItem `json:"items"`
}

// CountCondition valuta la condizione sugli elementi (del tipo dato, o di tutti i tipi se vuoto)
// che la persona può leggere, esclusi cancellati e bozze personali. Una condizione vuota è
// vera per tutti. Con una condizione non valida risponde ok=false e l'errore, senza contare.
func (s *Service) CountCondition(ctx context.Context, tx pgx.Tx, actor core.Actor, src, typeKey string) (*ConditionCount, error) {
	out := &ConditionCount{Items: []ConditionItem{}}
	c, err := core.ParseCondition(src)
	if err != nil {
		out.Error = err.Error()
		return out, nil
	}
	out.OK = true
	ids, err := elementsql.New(tx).ListConditionCandidates(ctx, elementsql.ListConditionCandidatesParams{TypeKey: typeKey, MaxRows: MaxCountElements + 1})
	if err != nil {
		return nil, err
	}
	if len(ids) > MaxCountElements {
		ids, out.Truncated = ids[:MaxCountElements], true
	}
	for _, id := range ids {
		el, err := s.Get(ctx, tx, actor, id)
		if errors.Is(err, core.ErrNotFound) {
			continue // non leggibile da questa persona
		}
		if err != nil {
			return nil, err
		}
		out.Total++
		f, err := s.ElementFacts(ctx, tx, el)
		if err != nil {
			return nil, err
		}
		if c.Eval(f) {
			out.Matched++
			if len(out.Items) < 5 {
				out.Items = append(out.Items, ConditionItem{Key: el.Key, Title: el.Title})
			}
		}
	}
	return out, nil
}
