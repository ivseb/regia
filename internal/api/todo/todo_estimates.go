package todo

import (
	"context"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// «Da fare», stime delle richieste: chi conosce il lavoro le verifica; se ne propone un'altra, decide chi segue la
// richiesta. L'importo è quello su cui la persona si pronuncia.
func (s *Server) todoEstimates(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	list, err := s.Demand.EstimatesToLookAt(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	out := make([]todoItem, 0, len(list))
	for _, w := range list {
		it := todoItem{Kind: "estimate_verify", ID: w.Element.ID, Key: w.Element.Key, Title: w.Element.Title, State: w.Element.State, Amount: w.Check.Amount}
		if p := w.Check.Proposal; p != nil {
			it.Kind, it.By, it.Note, it.Amount = "estimate_decide", p.By, p.Reason, &p.High
		}
		out = append(out, it)
	}
	return out, nil
}

// estimateWaits è chi deve ancora guardare la stima quando il passaggio è fermo perché manca il budget: il budget si scrive
// su quella. Vuoto se la stima non aspetta nessuno, o se aspetta chi legge, che ha già la sua voce.
func (s *Server) estimateWaits(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, step *todoTransition) (string, error) {
	if step == nil || !slices.ContainsFunc(step.Gates, func(g engine.GateResult) bool {
		return !g.Passed && g.Remedy != nil && g.Remedy.Kind == "budget"
	}) {
		return "", nil
	}
	c, err := s.Demand.EstimateCheckOf(ctx, tx, actor, el)
	if err != nil || !c.Waiting() || c.Mine {
		return "", err
	}
	if p := c.Proposal; p != nil {
		if p.Mine {
			return "", nil
		}
		return p.Who, nil
	}
	return c.Who, nil
}
