package todo

import (
	"context"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval"
	"regia/internal/modules/report"
)

// FillVulnExceptions aggiunge alle decisioni sulle eccezioni per vulnerabilità i dati su cui si
// decide: senza, chi approva vede solo il nome dell'applicazione.
func FillVulnExceptions(ctx context.Context, tx pgx.Tx, out []Decision) error {
	var steps []string
	for _, d := range out {
		if d.ApprovalSubject == approval.AreaVuln {
			steps = append(steps, d.StepID)
		}
	}
	if len(steps) == 0 {
		return nil
	}
	rows, err := tx.Query(ctx, `select st.id::text, x.id::text, x.number, x.reason, x.compensating, to_char(x.until, 'YYYY-MM-DD'), coalesce(m.display_name, ''),
			(select count(*) from findings f where f.tenant_id = x.tenant_id and f.exception_id = x.id)::int
		from approval_steps st
		join vuln_exceptions x on x.tenant_id = st.tenant_id and x.approval_request_id = st.request_id
		left join members m on m.tenant_id = x.tenant_id and m.id = x.requested_by
		where st.id = any($1::uuid[])`, steps)
	if err != nil {
		return err
	}
	byStep, byExc := map[string]*VulnException{}, map[string]*VulnException{}
	var excIDs []string
	for rows.Next() {
		var step, id string
		var number int
		e := &VulnException{Findings: []ExcFinding{}}
		if err := rows.Scan(&step, &id, &number, &e.Reason, &e.Compensating, &e.Until, &e.RequestedBy, &e.Total); err != nil {
			rows.Close()
			return err
		}
		e.Code = "EV-" + strconv.Itoa(number)
		byStep[step], byExc[id] = e, e
		excIDs = append(excIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(excIDs) > 0 {
		// Le più gravi prima, al massimo otto per eccezione: il totale dice se ce ne sono altre.
		frows, err := tx.Query(ctx, `select exc, id, cve, pkg, severity from (
				select f.exception_id::text as exc, f.id::text as id, coalesce(f.cve, '') as cve, coalesce(f.package, '') as pkg, f.severity,
				       row_number() over (partition by f.exception_id order by case f.severity when 'critical' then 4 when 'high' then 3 when 'medium' then 2 else 1 end desc, f.cve, f.id) as n
				from findings f where f.exception_id = any($1::uuid[])) t
			where n <= 8 order by exc, n`, excIDs)
		if err != nil {
			return err
		}
		for frows.Next() {
			var exc string
			var f ExcFinding
			if err := frows.Scan(&exc, &f.ID, &f.CVE, &f.Package, &f.Severity); err != nil {
				frows.Close()
				return err
			}
			if e := byExc[exc]; e != nil {
				e.Findings = append(e.Findings, f)
			}
		}
		frows.Close()
		if err := frows.Err(); err != nil {
			return err
		}
	}
	for i := range out {
		out[i].VulnException = byStep[out[i].StepID]
	}
	return nil
}

// FillDecisionContext riempie Context: chi ha chiesto per ogni decisione, e i dati di override e deroghe.
func FillDecisionContext(ctx context.Context, tx pgx.Tx, out []Decision) error {
	if len(out) == 0 {
		return nil
	}
	ids := make([]string, 0, len(out))
	for _, d := range out {
		ids = append(ids, d.StepID)
	}
	byStep := map[string]*Context{}
	get := func(id string) *Context {
		if byStep[id] == nil {
			byStep[id] = &Context{}
		}
		return byStep[id]
	}
	for _, fill := range []func(context.Context, pgx.Tx, []string, func(string) *Context) error{
		fillRequesters, fillOverrides, fillExceptions, fillTransfers, fillPhaseGates,
	} {
		if err := fill(ctx, tx, ids, get); err != nil {
			return err
		}
	}
	for i := range out {
		out[i].Context = byStep[out[i].StepID]
	}
	return nil
}

// fillRequesters dice chi ha chiesto ciascuna decisione.
func fillRequesters(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	rows, err := tx.Query(ctx, `select st.id::text, coalesce(m.display_name, '') from approval_steps st
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id
		left join members m on m.tenant_id = rq.tenant_id and m.id = rq.requested_by
		where st.id::text = any($1)`, ids)
	if err != nil {
		return err
	}
	var id, by string
	_, err = pgx.ForEachRow(rows, []any{&id, &by}, func() error {
		if by != "" {
			get(id).RequestedBy = by
		}
		return nil
	})
	return err
}

// fillOverrides aggiunge applicazione, ambiente, versione, motivo e durata degli override dei cancelli.
func fillOverrides(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	var id string
	rows, err := tx.Query(ctx, `select st.id::text, coalesce(app.title, ''), o.environment, coalesce(o.version, ''), o.reason, o.hours
		from approval_steps st join gate_overrides o on o.tenant_id = st.tenant_id and o.approval_request_id = st.request_id
		left join elements app on app.tenant_id = o.tenant_id and app.id = o.application_element_id
		where st.id::text = any($1)`, ids)
	if err != nil {
		return err
	}
	var app, env, ver, reason string
	var hours int
	_, err = pgx.ForEachRow(rows, []any{&id, &app, &env, &ver, &reason, &hours}, func() error {
		c := get(id)
		c.Application, c.Environment, c.Version, c.Reason, c.Hours = app, env, ver, reason, hours
		return nil
	})
	return err
}

// fillExceptions aggiunge requisito, motivo, misure compensative e scadenza delle deroghe.
func fillExceptions(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	var id, reason string
	rows, err := tx.Query(ctx, `select st.id::text, coalesce(rq.title, ''), x.reason, x.compensating, to_char(x.expires_on, 'YYYY-MM-DD')
		from approval_steps st join ext_exception x on x.tenant_id = st.tenant_id and x.approval_request_id = st.request_id
		left join elements rq on rq.tenant_id = x.tenant_id and rq.id = x.requirement_id
		where st.id::text = any($1)`, ids)
	if err != nil {
		return err
	}
	var reqTitle, comp, until string
	_, err = pgx.ForEachRow(rows, []any{&id, &reqTitle, &reason, &comp, &until}, func() error {
		c := get(id)
		c.Requirement, c.Reason, c.Compensating, c.Until = reqTitle, reason, comp, until
		return nil
	})
	return err
}

// fillTransfers aggiunge il motivo dei trasferimenti tra due aree, che non hanno una scheda da aprire.
func fillTransfers(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	var id, reason string
	rows, err := tx.Query(ctx, `select st.id::text, t.reason from approval_steps st
		join approval_requests rq on rq.tenant_id = st.tenant_id and rq.id = st.request_id and rq.element_id is null
		join allocation_transfers t on t.tenant_id = rq.tenant_id and t.approval_request_id = rq.id
		where st.id::text = any($1)`, ids)
	if err != nil {
		return err
	}
	_, err = pgx.ForEachRow(rows, []any{&id, &reason}, func() error {
		get(id).Reason = reason
		return nil
	})
	return err
}

// fillPhaseGates aggiunge la fase, quella che segue e i documenti interni dei cancelli di fase.
func fillPhaseGates(ctx context.Context, tx pgx.Tx, ids []string, get func(string) *Context) error {
	var id string
	rows, err := tx.Query(ctx, `select st.id::text, ph.name, coalesce((select nx.name from plan_phases nx where nx.project_id = ph.project_id and nx.ordinal > ph.ordinal order by nx.ordinal limit 1), ''),
			coalesce(de.title, ''), coalesce(d.status = 'accepted', false)
		from approval_steps st join plan_phases ph on ph.tenant_id = st.tenant_id and ph.gate_request_id = st.request_id
		left join ext_deliverable d on d.tenant_id = ph.tenant_id and d.plan_phase_id = ph.id and d.internal and d.status <> 'cancelled'
		left join elements de on de.tenant_id = d.tenant_id and de.id = d.element_id and de.deleted_at is null
		where st.id::text = any($1) order by de.number`, ids)
	if err != nil {
		return err
	}
	var phase, next, doc string
	var done bool
	_, err = pgx.ForEachRow(rows, []any{&id, &phase, &next, &doc, &done}, func() error {
		c := get(id)
		c.Phase, c.NextPhase = phase, next
		if doc != "" {
			c.Documents = append(c.Documents, ContextDocs{Title: doc, Approved: done})
		}
		return nil
	})
	return err
}

// DueReports: gli status report da scrivere (scadenza vicina o passata) sulle richieste di cui l'attore è
// project manager o, in mancanza, demand manager (gli stessi destinatari dei promemoria).
func DueReports(ctx context.Context, tx pgx.Tx, memberID string) ([]Report, error) {
	out := []Report{}
	st, err := report.GetSettings(ctx, tx)
	if err != nil || len(st.Phases) == 0 || st.Frequency == "off" {
		return out, err
	}
	today := time.Now().UTC().Format(time.DateOnly)
	rows, err := tx.Query(ctx, `
		select e.id::text, e.ref, e.title, to_char(sc.next_due, 'YYYY-MM-DD'),
		       exists (select 1 from status_reports sr where sr.element_id = e.id and sr.status = 'draft')
		from status_report_schedules sc
		join elements e on e.tenant_id = sc.tenant_id and e.id = sc.element_id and e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and e.resolved_at is null
		join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
		join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where o.name = any($1) and sc.next_due is not null and coalesce(sc.frequency, $2) <> 'off'
		  and sc.next_due - $3::int <= $4::date
		  and exists (select 1 from role_assignments sh join roles ro on ro.tenant_id = sh.tenant_id and ro.id = sh.role_id
		              where sh.element_id = e.id and ro.key in ('project_manager', 'demand_manager')
		                and assignment_held(sh.member_id, sh.group_id, sh.holder_unit_id, $5))
		order by sc.next_due limit 100`, st.Phases, st.Frequency, st.ReminderDays, today, memberID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var x Report
		if err := rows.Scan(&x.ID, &x.Key, &x.Title, &x.Due, &x.Draft); err != nil {
			rows.Close()
			return nil, err
		}
		x.Late = x.Due < today
		out = append(out, x)
	}
	rows.Close()
	return out, rows.Err()
}

// NextMeeting: la prima seduta in programma degli organi di cui l'attore fa parte; se non è di nessun
// organo, la prima del tenant, ma solo a chi legge tutta l'organizzazione (orgWide): chi legge alcune
// unità non apre le sedute degli altri organi.
func NextMeeting(ctx context.Context, tx pgx.Tx, memberID string, orgWide bool) (*Meeting, error) {
	for _, mine := range []bool{true, false} {
		if !mine && !orgWide {
			break
		}
		var m Meeting
		err := tx.QueryRow(ctx, `select m.scheduled_at, b.name, m.title
			from meetings m join governance_bodies b on b.tenant_id = m.tenant_id and b.id = m.body_id and not b.archived
			where m.status in ('planned', 'convened') and m.scheduled_at >= now()
			  and (not $2 or m.body_id in (
			        select bm.body_id from governance_body_members bm where bm.member_id = $1
			        union select bg.body_id from governance_body_groups bg where bg.group_id in (select member_groups($1))
			        union select b2.id from governance_bodies b2 where b2.chair_id = $1 or b2.secretary_id = $1))
			order by m.scheduled_at limit 1`, memberID, mine).Scan(&m.At, &m.Body, &m.Title)
		if err == nil {
			return &m, nil
		}
		if err != pgx.ErrNoRows {
			return nil, err
		}
	}
	return nil, nil
}
