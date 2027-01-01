package todo

import (
	"context"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/asks"
	"regia/internal/modules/todo"
)

// «Da fare», i soldi dei lavori approvati: quelli chiesti in più che non sono potuti andare alla firma da soli (a chi gestisce i
// budget) e quelli fermi su una richiesta il cui progetto è stato annullato (a chi la cura).
func (s *Server) todoMoney(ctx context.Context, tx pgx.Tx, actor engine.Actor, listed []todoItem) ([]todoItem, error) {
	waiting, err := asks.ToSend(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	out := make([]todoItem, 0, len(waiting))
	for _, w := range waiting {
		it := todoItem{Kind: todo.MoneyAskKind, ID: w.ID, Key: w.ElementKey, Title: w.ElementTitle, ContextID: w.ElementID, Note: w.Reason, By: w.AskedBy, Since: &w.AskedAt, Amount: &w.DeltaCents}
		if w.Blocked != nil {
			it.Blocked = &todo.Blocked{Code: w.Blocked.Code, Params: w.Blocked.Params}
		}
		out = append(out, it)
	}
	held, err := todo.HeldMoney(ctx, tx, actor)
	for _, h := range held {
		// La richiesta tornata indietro con il progetto ha già la sua voce, con i passi per chiuderla o rimetterla in portafoglio.
		if !slices.ContainsFunc(listed, func(it todoItem) bool { return it.ID == h.ID }) {
			out = append(out, h)
		}
	}
	return out, err
}
