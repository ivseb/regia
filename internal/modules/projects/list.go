package projects

import (
	"context"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Summary è un progetto nell'elenco, con i numeri principali (gli stessi della Panoramica).
type Summary struct {
	GateHeld      bool     `json:"gate_held,omitempty"`
	Coordinators  string   `json:"coordinators,omitempty"`
	ID            string   `json:"id"`
	Key           string   `json:"key"`
	Title         string   `json:"title"`
	State         string   `json:"state"`
	StateCategory string   `json:"state_category"`
	Template      string   `json:"template"`
	PM            *string  `json:"project_manager"`
	Requests      int      `json:"requests"`
	Progress      float64  `json:"progress"`
	Signal        string   `json:"signal"`
	Start         *string  `json:"start"`
	End           *string  `json:"end"`
	WorkPackages  int      `json:"work_packages"`
	NextMilestone *ItemRef `json:"next_milestone"`
	Late          int      `json:"late"`
	// Cancelli di fase in approvazione: quanti e da quanti giorni aspetta il più vecchio.
	GatesWaiting    int `json:"gates_waiting,omitempty"`
	GateWaitingDays int `json:"gate_waiting_days,omitempty"`
	// Report: il semaforo dell'ultimo status report inviato (green, amber, red); lo scrive il responsabile.
	Report string `json:"report,omitempty"`
}

// List elenca i progetti aperti (o tutti), i più recenti prima.
func (s *Service) List(ctx context.Context, tx pgx.Tx, actor engine.Actor, includeClosed bool) ([]Summary, error) {
	return s.ListPage(ctx, tx, actor, includeClosed, "", 200, 0, "")
}

func (s *Service) ListPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, includeClosed bool, filter string, limit, offset int, area string) ([]Summary, error) {
	if !actor.Has("element.read") {
		return nil, engine.ErrForbidden
	}
	scope, err := engine.AreaItems(ctx, tx, actor, area)
	if err != nil {
		return nil, err
	}
	hidden, err := s.eng.HiddenSpaces(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	if hidden == nil {
		hidden = []string{}
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlans)
	if err != nil {
		return nil, err
	}
	q := `select e.id::text from elements e
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = 'project'
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
        and not(e.space_id=any($1::uuid[])) and ($6::uuid[] is null or e.id=any($6))
        and ($2='' or strpos(lower(concat_ws(' ', e.ref,e.title,o.name)),lower($2))>0 or exists(
          select 1 from stakeholders sh
          join stakeholder_roles r on r.tenant_id=sh.tenant_id and r.id=sh.role_id
          left join members m on m.tenant_id=sh.tenant_id and m.id=sh.member_id
          left join groups g on g.tenant_id=sh.tenant_id and g.id=sh.group_id
          where sh.element_id=e.id and (r.key='project_manager' or r.key=any($3::text[]))
          and strpos(lower(concat_ws(' ',r.name,m.display_name,g.name)),lower($2))>0))`
	if !includeClosed {
		q += ` and coalesce(o.category, '') not in ('done', 'cancelled')`
	}
	rows, err := tx.Query(ctx, q+` order by e.created_at desc,e.id limit $4 offset $5`, hidden, filter, roles, limit, offset, scope)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	return s.projectSummaries(ctx, tx, actor, ids, roles)
}

func (s *Service) projectSummaries(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids, roles []string) ([]Summary, error) {
	out := make([]Summary, 0, len(ids))
	rd := s.reader(actor)
	for _, id := range ids {
		el, err := s.eng.Get(ctx, tx, actor, id)
		if err != nil {
			continue // non visibile all'attore
		}
		p, err := s.loadPlan(ctx, tx, el)
		if err != nil {
			return nil, err
		}
		n, err := s.numbersOf(ctx, tx, actor, p, false)
		if err != nil {
			return nil, err
		}
		// Nell'elenco serve solo il titolo della prossima milestone: si controlla quella, non tutto il piano.
		if nm := n.NextMilestone; nm != nil {
			ok, err := rd.can(ctx, tx, nm.ID)
			if err != nil {
				return nil, err
			}
			if !ok {
				nm.Title, nm.Team, nm.Restricted = "", nil, true
			}
		}
		sm := Summary{ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, StateCategory: el.StateCategory,
			Template: p.Project.Template, Requests: len(p.Project.Requests), Progress: n.Progress, Signal: n.Signal, GateHeld: slices.Contains(n.Reasons, "waiting_gate"),
			Start: n.Start, End: n.End, WorkPackages: n.WorkPackages, NextMilestone: n.NextMilestone, Late: len(n.Late)}
		if sm.Start == nil {
			sm.Start, sm.End = p.Project.Start, p.Project.End
		}
		for _, ph := range p.Phases {
			if ph.GateEnabled && ph.GateStatus == "pending" {
				sm.GatesWaiting++
				if ph.GateSince != nil {
					sm.GateWaitingDays = max(sm.GateWaitingDays, int(time.Since(*ph.GateSince).Hours()/24))
				}
			}
		}
		// Chiuso o annullato: il semaforo, i ritardi e i cancelli in attesa non dicono più niente.
		if el.StateCategory == "done" || el.StateCategory == "cancelled" {
			sm.Signal, sm.Late, sm.GatesWaiting, sm.GateWaitingDays = "none", 0, 0, 0
		}
		// Si distingue il ruolo formale di PM dagli altri ruoli abilitati a pianificare.
		if err := tx.QueryRow(ctx, `select
			string_agg(coalesce(m.display_name,g.name),', ' order by sh.created_at) filter(where r.key='project_manager'),
			coalesce(string_agg(r.name || ' · ' || coalesce(m.display_name,g.name),', ' order by sh.created_at) filter(where r.key<>'project_manager'),'')
			from stakeholders sh
			join stakeholder_roles r on r.tenant_id=sh.tenant_id and r.id=sh.role_id
			left join members m on m.tenant_id=sh.tenant_id and m.id=sh.member_id
			left join groups g on g.tenant_id=sh.tenant_id and g.id=sh.group_id
			where sh.element_id=$1 and (r.key='project_manager' or r.key=any($2::text[]))`, el.ID, roles).Scan(&sm.PM, &sm.Coordinators); err != nil {
			return nil, err
		}
		_ = tx.QueryRow(ctx, `select overall from status_reports where element_id = $1 and status = 'submitted' order by period_end desc limit 1`, el.ID).Scan(&sm.Report)
		out = append(out, sm)
	}
	return out, nil
}

// ProjectOfRequest restituisce il progetto in cui è confluita la richiesta (nil se non c'è).
func (s *Service) ProjectOfRequest(ctx context.Context, tx pgx.Tx, actor engine.Actor, requestRef string) (*Ref, bool, error) {
	req, err := s.eng.Get(ctx, tx, actor, requestRef)
	if err != nil {
		return nil, false, err
	}
	var r Ref
	err = tx.QueryRow(ctx, `select p.id::text, p.ref, p.title from project_requests pr
		join elements p on p.tenant_id = pr.tenant_id and p.id = pr.project_id and p.deleted_at is null and (p.confidential_root_id is null or conf_viewer_ok(p.confidential_root_id))
		join spaces s on s.tenant_id = p.tenant_id and s.id = p.space_id
		where pr.request_id = $1`, req.ID).Scan(&r.ID, &r.Key, &r.Title)
	if err == pgx.ErrNoRows {
		ok := false
		if req.TypeKey == RequestType {
			if ok, err = requestApproved(ctx, tx, req); err != nil {
				return nil, false, err
			}
		}
		return nil, ok, nil
	}
	if err != nil {
		return nil, false, err
	}
	return &r, true, nil
}
