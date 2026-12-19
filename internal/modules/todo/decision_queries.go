package todo

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// DecisionMeta è ciò che serve a riconoscere una decisione: l'oggetto dell'approvazione, il tipo
// dell'elemento, l'organo e le regole della politica con cui si è aperta.
type DecisionMeta struct {
	Subject, Type, Body string
	Rules               []byte
}

// DecisionMetas legge i metadati dei passi indicati, con le regole nella versione con cui la richiesta è nata
// (o, per le richieste vecchie, nella politica corrente).
func DecisionMetas(ctx context.Context, tx pgx.Tx, stepIDs []string) (map[string]DecisionMeta, error) {
	metas := map[string]DecisionMeta{}
	rows, err := tx.Query(ctx, `select st.id::text, rq.subject, coalesce(t.key, ''), coalesce(b.name, ''),
		coalesce((select v.rules from approval_policy_versions v where v.tenant_id = rq.tenant_id and v.policy_id = rq.policy_id and v.version = rq.policy_version),
		         (select p.rules from approval_policies p where p.id = rq.policy_id))
		from approval_steps st
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		left join elements e on (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.tenant_id = rq.tenant_id and e.id = rq.element_id
		left join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
		left join governance_bodies b on b.tenant_id = st.tenant_id and b.id = st.approver_body_id
		where st.id::text = any($1)`, stepIDs)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var m DecisionMeta
		if err := rows.Scan(&id, &m.Subject, &m.Type, &m.Body, &m.Rules); err != nil {
			rows.Close()
			return nil, err
		}
		metas[id] = m
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return metas, nil
}

// DecisionGap conta, per una richiesta, le valutazioni aperte (e tra queste le obbligatorie) e i requisiti da accettare.
type DecisionGap struct{ Open, Mandatory, Requirements int }

// DecisionGaps legge le valutazioni aperte e i requisiti proposti delle richieste indicate; le richieste senza nulla
// da segnalare non compaiono nel risultato.
func DecisionGaps(ctx context.Context, tx pgx.Tx, requestIDs []string) (map[string]*DecisionGap, error) {
	gap := map[string]*DecisionGap{}
	g := func(id string) *DecisionGap {
		if gap[id] == nil {
			gap[id] = &DecisionGap{}
		}
		return gap[id]
	}
	rows, err := tx.Query(ctx, `select x.request_id::text, count(*), count(*) filter (where x.mandatory)
		from ext_review x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		where x.request_id::text = any($1) and x.stage not in ('concluded', 'cancelled') and x.superseded_by is null
		group by x.request_id`, requestIDs)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var a, b int
		if err := rows.Scan(&id, &a, &b); err != nil {
			rows.Close()
			return nil, err
		}
		g(id).Open, g(id).Mandatory = a, b
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = tx.Query(ctx, `select x.request_id::text, count(*)
		from ext_requirement x join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		where x.request_id::text = any($1) and x.stage = 'proposed' group by x.request_id`, requestIDs)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			rows.Close()
			return nil, err
		}
		g(id).Requirements = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return gap, nil
}

// RequestSummaries dà l'inizio della descrizione (240 caratteri, spazi compattati) degli elementi indicati
// che ne hanno una.
func RequestSummaries(ctx context.Context, tx pgx.Tx, elementIDs []string) (map[string]string, error) {
	sums := map[string]string{}
	rows, err := tx.Query(ctx, `select id::text, left(btrim(regexp_replace(body_text, '\s+', ' ', 'g')), 240)
		from elements where id = any($1::uuid[]) and body_text <> ''`, elementIDs)
	if err != nil {
		return nil, err
	}
	var id, sum string
	if _, err := pgx.ForEachRow(rows, []any{&id, &sum}, func() error { sums[id] = sum; return nil }); err != nil {
		return nil, err
	}
	return sums, nil
}

// PendingChanges legge le change request in attesa dei progetti (o degli elementi) indicati, per identificativo.
func PendingChanges(ctx context.Context, tx pgx.Tx, projectIDs []string) (map[string]*Change, error) {
	// L'approvazione è aperta sul progetto: la change request è quella in attesa di quel progetto.
	rows, err := tx.Query(ctx, `select project_id::text, reason, to_char(proposed_end, 'YYYY-MM-DD'), to_char(current_target, 'YYYY-MM-DD'),
		proposed_budget_cents, current_budget_cents from ext_change_request
		where status = 'pending' and (project_id = any($1::uuid[]) or element_id = any($1::uuid[]))`, projectIDs)
	if err != nil {
		return nil, err
	}
	changes := map[string]*Change{}
	for rows.Next() {
		var id string
		c := &Change{}
		if err := rows.Scan(&id, &c.Reason, &c.ProposedEnd, &c.CurrentTarget, &c.ProposedBudgetCents, &c.CurrentBudgetCents); err != nil {
			rows.Close()
			return nil, err
		}
		changes[id] = c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return changes, nil
}

// impactRoles seleziona gli impatti di cui il membro $1 è referente (sull'impatto), del team o membro del team.
// Verificarlo prima evita di pianificare i join sul catalogo e sulle richieste quando il membro non ha impatti.
const impactRoles = `from delivery_impacts x
        left join org_units t on t.tenant_id = x.tenant_id and t.id = x.team_id
        where (exists (select 1 from stakeholders sh join stakeholder_roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id
		               where sh.element_id = x.element_id and sh.tenant_id=x.tenant_id and ro.key in ('team_lead', 'technical_analyst')
		                 and (sh.member_id = $1 or sh.group_id in (select member_groups($1))))
		       or t.manager_id = $1
		       or exists (select 1 from unit_members tm where tm.tenant_id = t.tenant_id and tm.unit_id = t.id and tm.member_id = $1))`

// MemberHasImpacts dice se il membro è referente di almeno un impatto, anche tramite gruppi e team.
func MemberHasImpacts(ctx context.Context, tx pgx.Tx, memberID string) (bool, error) {
	var involved bool
	err := tx.QueryRow(ctx, `select exists(select 1 `+impactRoles+`)`, memberID).Scan(&involved)
	return involved, err
}

// TeamImpactRows legge gli impatti del membro che aspettano una stima o una decisione (nelle fasi indicate),
// su richieste ancora aperte, i più prossimi alla scadenza per primi.
func TeamImpactRows(ctx context.Context, tx pgx.Tx, memberID string, states []string) ([]Impact, error) {
	rows, err := tx.Query(ctx, `with mine as materialized (
        select x.tenant_id,x.element_id,x.application_id,x.request_id,x.change_kind,x.team_id,x.estimate_effort_days,t.name team_name `+impactRoles+`
    )
    select e.id::text, e.ref, e.title, coalesce(o.name, ''), r.ref, r.title, ap.title,
		       x.change_kind, x.team_id::text, x.team_name, x.estimate_effort_days::float8,
		       to_char(e.start_at, 'YYYY-MM-DD'), to_char(e.due_at, 'YYYY-MM-DD')
		from mine x
		join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and not e.is_draft
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		join elements r on r.tenant_id = x.tenant_id and r.id = x.request_id and r.deleted_at is null and (r.confidential_root_id is null or conf_viewer_ok(r.confidential_root_id))
		join spaces rs on rs.tenant_id = r.tenant_id and rs.id = r.space_id
		join options ro on ro.tenant_id = r.tenant_id and ro.id = r.state_id
		join elements ap on (ap.confidential_root_id is null or conf_viewer_ok(ap.confidential_root_id)) and ap.tenant_id = x.tenant_id and ap.id = x.application_id

		where o.name = any($2)
		  -- La valutazione d'impatto di una richiesta conclusa o respinta non è più una cosa da fare.
		  and r.resolved_at is null and ro.category not in ('done', 'cancelled')
		order by e.due_at nulls last, e.created_at
		limit 100`, memberID, states)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Impact, error) {
		var i Impact
		err := r.Scan(&i.ID, &i.Key, &i.Title, &i.State, &i.RequestKey, &i.RequestTitle, &i.Application, &i.ChangeKind, &i.TeamID, &i.Team,
			&i.EffortDays, &i.From, &i.To)
		i.Transitions = []Transition{}
		return i, err
	})
}

// UnsubmittedWeeks legge le settimane con ore registrate dal membro e non ancora inviate né approvate,
// dalle sei precedenti a quella che inizia il lunedì indicato.
func UnsubmittedWeeks(ctx context.Context, tx pgx.Tx, memberID, monday string) ([]Week, error) {
	rows, err := tx.Query(ctx, `
		select to_char(date_trunc('week', l.work_date), 'YYYY-MM-DD') as wk, sum(l.minutes)::int
		from work_logs l
		where l.member_id = $1 and l.work_date >= $2::date - 42 and l.work_date < $2::date + 7
		group by wk
		having not exists (select 1 from timesheets t where t.member_id = $1 and to_char(t.week_start, 'YYYY-MM-DD') = to_char(date_trunc('week', min(l.work_date)), 'YYYY-MM-DD')
		                   and t.status in ('submitted', 'approved'))
		   and sum(l.minutes) > 0
		order by wk`, memberID, monday)
	if err != nil {
		return nil, err
	}
	var out []Week
	for rows.Next() {
		var w Week
		if err := rows.Scan(&w.Week, &w.Minutes); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, w)
	}
	rows.Close()
	return out, rows.Err()
}

// WeekDayMinutes dà i minuti registrati dal membro in ciascun giorno della settimana che inizia il lunedì indicato.
func WeekDayMinutes(ctx context.Context, tx pgx.Tx, memberID, week string) ([]int, error) {
	days := make([]int, 7)
	rows, err := tx.Query(ctx, `select work_date - $2::date, sum(minutes)::int from work_logs
		where member_id = $1::uuid and work_date >= $2::date and work_date < $2::date + 7 group by 1`, memberID, week)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var d, m int
		if err := rows.Scan(&d, &m); err != nil {
			rows.Close()
			return nil, err
		}
		if d >= 0 && d < 7 {
			days[d] = m
		}
	}
	rows.Close()
	return days, rows.Err()
}
