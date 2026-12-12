package api

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// «Da fare», richieste il cui progetto è stato annullato. Il processo riporta la richiesta a chi governa la
// domanda in una fase fuori percorso, da cui si chiude o si rimette in portafoglio (modello «Dal demand al
// progetto»): quella fase non è tra quelle «da far avanzare» (engine/da_avanzare.go), quindi senza questa voce la
// richiesta tornerebbe indietro senza che nessuno la trovi. La voce va a chi ha un ruolo sulla richiesta e da lì
// può fare almeno un passaggio. I nomi delle fasi non contano: conta che il progetto sia annullato e che la
// richiesta sia ferma fuori percorso.
func (s *Server) todoCancelledProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, listed []todoItem) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select e.id::text, p.id::text, coalesce(p.ref, ''), p.title
		from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'business_request'
		join project_requests pr on pr.tenant_id = e.tenant_id and pr.request_id = e.id
		join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null
		     and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
		join options po on po.tenant_id = p.tenant_id and po.id = p.state_id and po.category = 'cancelled'
		where `+requestMine+`
		order by e.updated_at limit 50`, actor.MemberID)
	if err != nil {
		return nil, err
	}
	type cand struct{ id, prjID, prjKey, prjTitle string }
	cands, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (cand, error) {
		var x cand
		return x, r.Scan(&x.id, &x.prjID, &x.prjKey, &x.prjTitle)
	})
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, c := range cands {
		already := false
		for _, it := range listed {
			already = already || it.ID == c.id
		}
		if already {
			continue
		}
		el, err := s.eng.Get(ctx, tx, actor, c.id)
		if err != nil {
			if forbiddenIsEmpty(err) == nil {
				continue
			}
			return nil, err
		}
		phases, _, err := s.eng.Phases(ctx, tx, el)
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
		steps, err := s.eng.Available(ctx, tx, actor, el)
		if err != nil {
			return nil, err
		}
		if len(steps) == 0 {
			continue
		}
		out = append(out, todoItem{Kind: "project_cancelled", ID: el.ID, Key: el.Key, Title: el.Title, State: el.State,
			Context: c.prjTitle, ContextKey: c.prjKey, ContextID: c.prjID})
	}
	return out, nil
}
