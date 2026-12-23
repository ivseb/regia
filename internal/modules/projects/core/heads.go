package core

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/sqlval"
)

// ReadableProjects restituisce, nell'ordine dell'elenco, i progetti che l'attore legge, con i soli dati che servono a
// caricarne il piano: chiave, titolo, stato e date. Chi manca non esiste o non è visibile all'attore.
func (s *Service) ReadableProjects(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]*engine.Element, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := changesql.New(tx).ProjectHeads(ctx, changesql.ProjectHeadsParams{Ids: ids, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	readable, err := s.Eng.CanReadMany(ctx, tx, actor, ids)
	if err != nil {
		return nil, err
	}
	heads := make(map[string]*engine.Element, len(rows))
	for _, r := range rows {
		if readable[r.ID] {
			heads[r.ID] = &engine.Element{ID: r.ID, Key: r.Ref, TypeKey: TypeProject, Title: r.Title, State: r.State, StateCategory: r.StateCategory,
				StartAt: r.StartAt, DueAt: r.DueAt}
		}
	}
	out := make([]*engine.Element, 0, len(heads))
	for _, id := range ids {
		if el := heads[id]; el != nil {
			out = append(out, el)
		}
	}
	return out, nil
}
