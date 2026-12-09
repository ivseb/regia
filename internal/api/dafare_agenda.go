package api

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/governance"
)

// «Da fare» → «Agenda degli organi» (ondata 5, C10): per chi presiede o verbalizza un organo prenotabile, le
// date da promettere dopo una seduta e gli esiti promessi da consegnare, con la scadenza in evidenza.
func (s *Server) todoAgenda(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *todoResponse, full bool) error {
	items, err := s.gov.OfficerTodos(ctx, tx, actor)
	if err != nil {
		return err
	}
	out.Counts.Agenda = len(items)
	if full {
		out.Agenda = items
	} else {
		out.Agenda = []governance.BookingTodo{}
	}
	return nil
}
