package todo

import (
	"context"
	"strings"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/todo"
)

// «Da fare», richieste il cui progetto è stato annullato. Il processo riporta la richiesta a chi governa la
// domanda in una fase fuori percorso, da cui si chiude o si rimette in portafoglio (modello «Dal demand al
// progetto»): quella fase non è tra quelle «da far avanzare» (engine/to_advance.go), quindi senza questa voce la
// richiesta tornerebbe indietro senza che nessuno la trovi. La voce va a chi ha un ruolo sulla richiesta e da lì
// può fare almeno un passaggio. I nomi delle fasi non contano: conta che il progetto sia annullato e che la
// richiesta sia ferma fuori percorso.
func (s *Server) todoCancelledProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, listed []todoItem) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	cands, err := todo.CancelledProjectCandidates(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, c := range cands {
		already := false
		for _, it := range listed {
			already = already || it.ID == c.ID
		}
		if already {
			continue
		}
		el, err := s.Engine.Get(ctx, tx, actor, c.ID)
		if err != nil {
			if forbiddenIsEmpty(err) == nil {
				continue
			}
			return nil, err
		}
		phases, _, err := s.Engine.Phases(ctx, tx, el)
		if err != nil {
			return nil, err
		}
		parked := false
		for _, ph := range phases {
			parked = parked || (strings.EqualFold(ph.Name, el.State) && ph.OffPath)
		}
		if !parked {
			continue
		}
		steps, err := s.Engine.Available(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		if len(steps) == 0 {
			continue
		}
		out = append(out, todoItem{Kind: "project_cancelled", ID: el.ID, Key: el.Key, Title: el.Title, State: el.State,
			Context: c.ProjectTitle, ContextKey: c.ProjectKey, ContextID: c.ProjectID})
	}
	return out, nil
}
