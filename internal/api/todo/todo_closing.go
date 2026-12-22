package todo

import (
	"context"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report"
	"regia/internal/modules/todo"
)

// «Il richiedente chiede di chiuderla»: la richiesta di chiusura
// (report/portal_closing.go) diventa una voce delle richieste del demand manager, con il motivo e i pulsanti
// per chiuderla o per rispondere. Se nessuno ha il ruolo, la voce arriva all'amministratore. Sparisce
// quando la richiesta è decisa. Step è il passaggio che la chiude, se da questa fase c'è.
func (s *Server) todoCloseAsks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	admin := engine.ActsAsAdmin(actor)
	list, err := todo.ClosureAsks(ctx, tx, actor.MemberID, admin)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, x := range list {
		since := x.At
		it := todoItem{Kind: "close_asked", ID: x.ID, Key: x.Key, Title: x.Title, State: x.State, By: x.By, Note: x.Reason, Since: &since}
		// Il passaggio che la chiude, se da questa fase c'è (il motivo del richiedente lo scrive il server).
		if el, err := s.Engine.Get(ctx, tx, actor, x.ElementID); err == nil {
			trs, err := s.Engine.Available(ctx, tx, actor, el)
			if err != nil {
				return nil, err
			}
			if t, ok, err := report.CloseTarget(ctx, tx, el, trs); err != nil {
				return nil, err
			} else if ok {
				it.Step = stepOf(&engine.AdvanceStep{TransitionView: t})
			}
		} else if forbiddenIsEmpty(err) != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, nil
}
