package api

import (
	"context"
	"errors"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/platform/rbac"
)

// Dal giro di usabilità sui «Da fare» di ogni ruolo (P8, L1, L20, L32): ciò che non è lavoro mio ma
// che chi guarda deve sapere, senza gonfiare il totale.
//
//	stalled        i progetti di cui sono PM con un'approvazione ferma: quale, da quando, chi deve decidere
//	releases       rilasci pianificati e quelli in ritardo sulla data prevista (per chi gestisce i rilasci)
//	to_decide      le cose da decidere del DevSecOps (pannello «Da decidere»), per chi gestisce i rilasci o il DevSecOps (R11)
//	test_cycle     cicli di test aperti con casi non eseguiti dai colleghi del mio gruppo

type todoReleases struct {
	Planned int `json:"planned"`
	Late    int `json:"late"`
}

// todoDecide: quante cose chiedono una decisione nel DevSecOps e in quanti prodotti.
type todoDecide struct {
	Count    int `json:"count"`
	Products int `json:"products"`
}

// todoStalled: le approvazioni ferme sui miei progetti (engine/approval/progetti_fermi.go).
func (s *Server) todoStalled(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if s.approvals == nil || actor.MemberID == "" {
		return nil, nil
	}
	list, err := s.approvals.StalledProjects(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	out := make([]todoItem, 0, len(list))
	for _, w := range list {
		since := w.Since
		it := todoItem{Kind: "project_stalled", ID: w.RequestID, Key: w.ElementKey, Title: w.Title, Context: w.ProjectTitle, ContextKey: w.ProjectKey,
			State: w.Stage, Note: w.Subject, Since: &since, Late: w.Overdue, Assignee: joinNames(w.Who)}
		if w.DueAt != nil {
			it.Due = w.DueAt.AddDate(0, 0, -1).Format("2006-01-02")
		}
		out = append(out, it)
	}
	return out, nil
}

func joinNames(n []string) string {
	s := ""
	for i, x := range n {
		if i > 0 {
			s += ", "
		}
		s += x
	}
	return s
}

// todoReleaseSummary: per chi gestisce i rilasci, quanti sono pianificati e quanti hanno la data prevista passata.
func (s *Server) todoReleaseSummary(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*todoReleases, error) {
	if !actor.Has(rbac.ReleaseManage) {
		return nil, nil
	}
	var r todoReleases
	err := tx.QueryRow(ctx, `select count(*)::int, count(*) filter (where planned_for < current_date)::int
		from release_plans where status = 'planned'`).Scan(&r.Planned, &r.Late)
	if err != nil || r.Planned == 0 {
		return nil, err
	}
	return &r, nil
}

// todoGroupCycles: i cicli di test aperti con casi ancora da eseguire assegnati ai colleghi dei miei gruppi,
// quando nessuno è assegnato a me (altrimenti il ciclo è già tra i miei casi).
func (s *Server) todoGroupCycles(ctx context.Context, tx pgx.Tx, actor engine.Actor, mine []string) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select s.id::text, s.name, count(*)::int, array_agg(distinct m.display_name order by m.display_name)
		from test_sets s
		join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
		join members m on m.tenant_id = i.tenant_id and m.id = i.assignee_id
		where s.origin = 'native' and s.status = 'open' and i.status in ('no_run', 'not_completed', 'blocked')
		  and i.assignee_id <> $1::uuid and not (s.id::text = any($2))
		  and exists (select 1 from test_set_items x where x.assignee_id = $1) -- solo chi esegue test davvero
		  and exists (select 1 from group_members gm where gm.member_id = i.assignee_id and gm.group_id in (select member_groups($1)))
		group by s.id, s.name, s.starts_on order by s.starts_on nulls last, s.name limit 20`, actor.MemberID, mine)
	if err != nil {
		return nil, err
	}
	var out []todoItem
	var (
		id, name string
		n        int
		who      []string
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &name, &n, &who}, func() error {
		out = append(out, todoItem{Kind: "test_cycle", ID: id, Title: name, ContextID: id, Note: strconv.Itoa(n), Assignee: joinNames(who)})
		return nil
	})
	return out, err
}

// todoToDecide: le cose da decidere del DevSecOps, per chi gestisce i rilasci o il DevSecOps. Senza niente da
// decidere la riga non compare.
func (s *Server) todoToDecide(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*todoDecide, error) {
	if s.dso == nil || !(actor.Has(rbac.ReleaseManage) || actor.Has(rbac.DevsecopsAdmin)) {
		return nil, nil
	}
	list, err := s.dso.DecisionsOf(ctx, tx, actor, devsecops.MatrixFilter{})
	if err != nil {
		if errors.Is(err, engine.ErrForbidden) {
			return nil, nil
		}
		return nil, err
	}
	if len(list.Items) == 0 {
		return nil, nil
	}
	return &todoDecide{Count: len(list.Items), Products: list.Products}, nil
}
