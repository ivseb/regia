package todo

import (
	"context"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/todo"
)

// todoProjectSteps dà i progetti fermi su chi guarda: il passaggio in avanti spetta a un ruolo che ha sul progetto e i
// controlli sono superati, quindi manca solo lui. I nomi delle fasi non contano: decide il processo, che riserva il
// passaggio a un ruolo. Chi guida il progetto non riceve la voce: lo porta avanti dalla sua pagina.
func (s *Server) todoProjectSteps(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	ids, err := todo.HeldProjects(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, id := range ids {
		el, err := s.Engine.Get(ctx, tx, actor, id)
		if err != nil {
			if forbiddenIsEmpty(err) == nil {
				continue
			}
			return nil, err
		}
		steps, err := s.Engine.ForwardSteps(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		for i := range steps {
			st := &steps[i]
			if len(st.Roles) == 0 || len(st.Blocked) > 0 {
				continue
			}
			mine, err := engine.HasRole(ctx, tx, el.ID, actor.MemberID, st.Roles)
			if err != nil {
				return nil, err
			}
			if mine {
				since := el.UpdatedAt
				out = append(out, todoItem{Kind: "project_step", ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, Since: &since, Step: stepOf(st)})
				break
			}
		}
	}
	return out, nil
}
