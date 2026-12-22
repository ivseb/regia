package todo

import (
	"context"
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	profilehttp "regia/internal/api/profile"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/todo"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
)

func (s *Server) todoAuditWatch(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.GRC == nil {
		return nil, nil
	}
	reqs, err := s.GRC.OpenRequests(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, q := range reqs {
		at := q.RequestedAt
		out = append(out, todoItem{Kind: "audit_watch", ID: q.ID, Title: q.Title, Context: q.Control.Title, ContextKey: q.Control.Key, ContextID: q.Control.ID,
			Due: q.Due, Late: q.Overdue, By: q.RequestedBy, Since: &at, Note: q.Engagement, Assignee: q.Assignee})
	}
	return out, nil
}

// bornEpics: gli epic del work package (o del suo impatto), con la board su cui stanno. Dopo
// «Accetta il work package» «Da fare» porta all'epic appena nato, dove si aggiungono le story.
func (s *Server) bornEpics(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ctx := r.Context()
		el, err := s.Engine.Get(ctx, tx, shared.ActorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		ids, err := work.EpicsOfWorkPackage(ctx, tx, el.ID)
		if err != nil {
			return nil, err
		}
		items, err := todo.BornEpics(ctx, tx, ids)
		if items == nil {
			items = []todo.BornEpic{}
		}
		return itemsOut[todo.BornEpic]{Items: items}, err
	})
}

// SitsInBody: il membro è presidente, segretario o membro di un organo attivo.
func SitsInBody(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	bodies, err := profilehttp.BodiesOf(ctx, tx, memberID)
	return len(bodies) > 0, err
}
