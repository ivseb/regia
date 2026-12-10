package api

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// «In attesa di altri» (verifica di usabilità, L9): le firme e le approvazioni che ho chiesto io e che
// aspettano qualcuno, ognuna con chi deve decidere, da quando, la scadenza e il «Sollecita». È in sola
// lettura rispetto al totale di «Da fare» (non è lavoro mio): come le richieste dell'auditor seguite.
func (s *Server) todoWaiting(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.approvals == nil {
		return nil, nil
	}
	list, err := s.approvals.WaitingOn(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	out := make([]todoItem, 0, len(list))
	for _, w := range list {
		// Se la richiesta aspetta me non sto aspettando altri: sta già tra le decisioni o tra le cose da rivedere (N7).
		if w.OnMe {
			continue
		}
		since := w.Since
		it := todoItem{Kind: "waiting_approval", ID: w.RequestID, Key: w.ElementKey, Title: w.Title, Context: w.Stage, ContextID: w.ElementID,
			Note: w.Subject, Since: &since, Late: w.Overdue, Assignee: strings.Join(w.Who, ", "), RemindedAt: w.RemindedAt}
		if w.DueAt != nil {
			// La scadenza è la fine del giorno: si dà il giorno (come in solleciti.go).
			it.Due = w.DueAt.AddDate(0, 0, -1).Format("2006-01-02")
		}
		out = append(out, it)
	}
	return out, nil
}
