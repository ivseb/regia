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
	// Top: le prime cose da decidere (al massimo 3, già in ordine di urgenza): quale applicazione, quale versione,
	// che cosa si aspetta, con il pannello dove si decide (L32).
	Top []devsecops.Decision `json:"top"`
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
	ask, err := s.todoGateToAsk(ctx, tx, actor.MemberID)
	if err != nil {
		return nil, err
	}
	return append(out, ask...), nil
}

// todoGateToAsk (L1): il cancello della fase corrente che si può chiedere e non è stato chiesto, sui progetti di cui
// sono project manager. Vale solo se il progetto è fermo davvero: il lavoro della fase è finito e i documenti richiesti
// sono approvati (una fase a metà non è «ferma»), oppure il cancello è stato respinto. Note «to_ask» le distingue
// dalle approvazioni aperte; State è la fase.
func (s *Server) todoGateToAsk(ctx context.Context, tx pgx.Tx, memberID string) ([]todoItem, error) {
	rows, err := tx.Query(ctx, `select ph.id::text, p.id::text, p.ref, p.title, ph.name
		from plan_phases ph
		join elements p on p.tenant_id = ph.tenant_id and p.id = ph.project_id and p.deleted_at is null and p.resolved_at is null
			and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
		join element_types t on t.tenant_id = p.tenant_id and t.id = p.type_id and t.key = 'project'
		where ph.gate_enabled and ph.gate_status in ('open', 'rejected')
		  and ph.ordinal = (select min(x.ordinal) from plan_phases x where x.project_id = p.id and x.gate_enabled and x.gate_status <> 'approved')
		  and exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'project_manager'
			where sh.element_id = p.id and (sh.member_id = $1 or sh.group_id in (select member_groups($1))))
		  and (ph.gate_status = 'rejected' or exists (select 1 from ext_deliverable dl where dl.plan_phase_id = ph.id and dl.internal and not dl.no_longer_required)
			or exists (select 1 from ext_work_package w where w.phase_id = ph.id))
		  and not exists (select 1 from (select element_id, phase_id from ext_work_package union all select element_id, phase_id from ext_milestone) v
			join elements e on e.id = v.element_id and e.deleted_at is null join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			where v.phase_id = ph.id and o.category not in ('done', 'cancelled'))
		order by p.ref limit 20`, memberID)
	if err != nil {
		return nil, err
	}
	out := []todoItem{}
	var id, project, ref, title, phase string
	projects := []string{}
	if _, err = pgx.ForEachRow(rows, []any{&id, &project, &ref, &title, &phase}, func() error {
		out = append(out, todoItem{Kind: "project_stalled", ID: id, Key: ref, Title: title, Context: title, ContextKey: ref, State: phase, Note: "to_ask"})
		projects = append(projects, project)
		return nil
	}); err != nil || s.proj == nil || s.proj.DocsGate == nil {
		return out, err
	}
	ready := []todoItem{}
	for i, it := range out {
		missing, _, err := s.proj.DocsGate(ctx, tx, projects[i], it.ID)
		if err != nil {
			return nil, err
		}
		if len(missing) == 0 {
			ready = append(ready, it)
		}
	}
	return ready, nil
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

// todoGroupCycles: i cicli di test aperti con casi ancora da eseguire assegnati ai colleghi dei miei gruppi o a
// nessuno, quando nessuno è assegnato a me (altrimenti il ciclo è già tra i miei casi). Per chi esegue i test: ha il
// ruolo «Tester», oppure gliene hanno già assegnato uno.
func (s *Server) todoGroupCycles(ctx context.Context, tx pgx.Tx, actor engine.Actor, mine []string) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select s.id::text, s.name, count(*)::int, coalesce(array_agg(distinct m.display_name order by m.display_name) filter (where m.id is not null), '{}')
		from test_sets s
		join test_set_items i on i.tenant_id = s.tenant_id and i.test_set_id = s.id
		left join members m on m.tenant_id = i.tenant_id and m.id = i.assignee_id
		where s.origin = 'native' and s.status = 'open' and i.status in ('no_run', 'not_completed', 'blocked')
		  and i.assignee_id is distinct from $1::uuid and not (s.id::text = any($2))
		  and (exists (select 1 from test_set_items x where x.assignee_id = $1)
		    or exists (select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
		      where ro.key = 'tester' and (ra.member_id = $1 or ra.group_id in (select member_groups($1)))))
		  and (i.assignee_id is null or exists (select 1 from group_members gm where gm.member_id = i.assignee_id and gm.group_id in (select member_groups($1))))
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
	top := list.Items
	if len(top) > 3 {
		top = top[:3]
	}
	return &todoDecide{Count: len(list.Items), Products: list.Products, Top: top}, nil
}
