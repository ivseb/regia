package work

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Voci di piano dei progetti nel tempo e nel «Mio lavoro» (terza ondata di correzioni di
// usabilità, G29). Chi lavora su progetti a cascata o con un fornitore registra le ore sui work
// package e sulle attività di piano, che non stanno su nessuna board: il foglio ore e «Mio lavoro»
// le propongono. Sono quelle aperte, di progetti aperti, assegnate alla persona o pianificate su
// un team di cui fa parte (anche come referente). Il modulo work legge le tabelle dei progetti
// senza dipendere dal loro pacchetto (i progetti dipendono dal lavoro, non il contrario).

// planTeamsSQL: i team della persona $1 (membro o referente, non archiviati).
const planTeamsSQL = `select tm.team_id from team_members tm join teams t on t.tenant_id = tm.tenant_id and t.id = tm.team_id and not t.archived
		where tm.member_id = $1::uuid
		union select id from teams where lead_id = $1::uuid and not archived`

// planItemsSQL: le voci di piano della persona $1, con il progetto. Le colonne: id, chiave,
// titolo, tipo, fase, chiave e titolo del progetto, assegnata alla persona.
const planItemsSQL = `
	with my_teams as (` + planTeamsSQL + `),
	items as (
		select w.element_id as id, w.project_id from ext_work_package w
		where w.team_id in (select team_id from my_teams)
		union
		select a.element_id, a.project_id from ext_plan_activity a
		join ext_work_package w on w.tenant_id = a.tenant_id and w.element_id = a.work_package_id
		where w.team_id in (select team_id from my_teams)
		union
		select w.element_id, w.project_id from ext_work_package w join elements x on x.tenant_id = w.tenant_id and x.id = w.element_id
		where x.assignee_id = $1::uuid
		union
		select a.element_id, a.project_id from ext_plan_activity a join elements x on x.tenant_id = a.tenant_id and x.id = a.element_id
		where x.assignee_id = $1::uuid)
	select e.id::text, s.key || '-' || e.number, e.title, t.key, coalesce(o.name, ''),
	       ps.key || '-' || p.number, p.title, e.assignee_id is not distinct from $1::uuid
	from items i
	join elements e on e.tenant_id = app_tenant() and e.id = i.id and e.deleted_at is null and not e.is_draft
	     and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
	join elements p on p.tenant_id = e.tenant_id and p.id = i.project_id and p.deleted_at is null
	     and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
	join spaces ps on ps.tenant_id = p.tenant_id and ps.id = p.space_id
	left join options po on po.tenant_id = p.tenant_id and po.id = p.state_id
	where coalesce(o.category, '') not in ('done', 'cancelled') and coalesce(po.category, '') not in ('done', 'cancelled')
	order by (e.assignee_id is not distinct from $1::uuid) desc, (coalesce(o.category, '') = 'in_progress') desc,
	         ps.key, p.number, t.key = 'plan_activity', e.number
	limit 60`

// PlanItem è una voce di piano proposta: il work package o l'attività con il suo progetto.
type PlanItem struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	Title    string `json:"title"`
	Type     string `json:"type"`
	State    string `json:"state"`
	Project  string `json:"project"`
	ProjectT string `json:"project_title"`
	Assigned bool   `json:"assigned"`
}

func planItemsOf(ctx context.Context, tx pgx.Tx, memberID string) ([]PlanItem, error) {
	rows, err := tx.Query(ctx, planItemsSQL, memberID)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (PlanItem, error) {
		var p PlanItem
		return p, r.Scan(&p.ID, &p.Key, &p.Title, &p.Type, &p.State, &p.Project, &p.ProjectT, &p.Assigned)
	})
	if out == nil {
		out = []PlanItem{}
	}
	return out, err
}

// PlanItems sono le voci di piano dei progetti in cui lavora l'attore («Mio lavoro»).
func (s *Service) PlanItems(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]PlanItem, error) {
	if !actor.Has("element.read") || actor.MemberID == "" {
		return []PlanItem{}, nil
	}
	return planItemsOf(ctx, tx, actor.MemberID)
}

// onPlanTeam: l'elemento è un work package, o un'attività di un work package, pianificato su un
// team di cui l'attore fa parte. Chi ci lavora registra le ore anche senza element.write.
func onPlanTeam(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (bool, error) {
	if actor.MemberID == "" {
		return false, nil
	}
	var ok bool
	err := tx.QueryRow(ctx, `with my_teams as (`+planTeamsSQL+`)
		select exists (select 1 from ext_work_package w where w.element_id = $2::uuid and w.team_id in (select team_id from my_teams))
		    or exists (select 1 from ext_plan_activity a join ext_work_package w on w.tenant_id = a.tenant_id and w.element_id = a.work_package_id
		               where a.element_id = $2::uuid and w.team_id in (select team_id from my_teams))`, actor.MemberID, elementID).Scan(&ok)
	return ok, err
}
