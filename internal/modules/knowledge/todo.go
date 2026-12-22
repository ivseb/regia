package knowledge

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
)

// Il lavoro di Knowledge per «Da fare»: le prese visione obbligatorie che
// toccano alla persona e i documenti in revisione in cui è revisore o approvatore. Le condizioni sono
// quelle della pagina «Documenti» (indicators.go, Home): cambia solo il limite.

// ToDo sono le due code della persona.
type ToDo struct {
	Readings []MyReading `json:"readings"`
	Review   []Recent    `json:"review"`
}

// ToDoOf legge le due code dell'attore negli spazi che può leggere.
func (s *Service) ToDoOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, limit int) (*ToDo, error) {
	out := &ToDo{Readings: []MyReading{}, Review: []Recent{}}
	if actor.MemberID == "" {
		return out, nil
	}
	spaces, err := s.Spaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, sp := range spaces {
		if sp.Rights.Read {
			ids = append(ids, sp.ID)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	q := knowledgesql.New(tx)
	readings, err := q.MyReadings(ctx, knowledgesql.MyReadingsParams{SpaceIds: ids, MemberID: actor.MemberID, MaxRows: int64(limit)})
	if err != nil {
		return nil, err
	}
	for _, r := range readings {
		out.Readings = append(out.Readings, myReadingOf(r))
	}
	review, err := q.ReviewQueue(ctx, knowledgesql.ReviewQueueParams{SpaceIds: ids, MemberID: actor.MemberID, MaxRows: int64(limit)})
	if err != nil {
		return nil, err
	}
	for _, r := range review {
		out.Review = append(out.Review, Recent(r))
	}
	return out, nil
}
