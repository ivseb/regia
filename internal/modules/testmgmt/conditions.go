package testmgmt

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/modules/deadlines"
	"regia/internal/platform/i18n"
	"strings"
	"time"
)

type Condition struct {
	ID         string `json:"id"`
	Defect     string `json:"defect"`
	Owner      string `json:"owner"`
	Verifier   string `json:"verifier"`
	Rationale  string `json:"rationale"`
	Workaround string `json:"workaround"`
	Due        string `json:"due"`
	Version    string `json:"version"`
	Evidence   string `json:"evidence"`
	Reason     string `json:"reason"`
}

func (s *Service) SetCondition(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, c Condition) error {
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	if c.ID != "" {
		return closeCondition(ctx, tx, a, id, c)
	}
	if !a.Has(PermWrite) && !engine.ActsAsAdmin(a) {
		return engine.ErrForbidden
	}
	if !engine.IsUUID(c.Defect) || !engine.IsUUID(c.Owner) || !engine.IsUUID(c.Verifier) ||
		strings.TrimSpace(c.Rationale) == "" || strings.TrimSpace(c.Workaround) == "" || strings.TrimSpace(c.Version) == "" {
		return planError(ctx)
	}
	if _, err := time.Parse(time.DateOnly, c.Due); err != nil {
		return planError(ctx)
	}
	if err := planAudit(ctx, tx, a, id, "testing.condition.propose", c.Reason); err != nil {
		return err
	}
	if err := s.prepareCondition(ctx, tx, a, id, c); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `insert into acceptance_conditions(tenant_id,cycle_id,defect_id,owner_id,verifier_id,rationale,workaround,target_version,due_on)
 select app_tenant(),s.id,d.id,$3,$4,$5,$6,$7,$8::text::date from test_sets s
 join test_defects d on d.id=$2 and s.id=any(d.test_set_ids) and d.open and d.severity in ('medium','low')
 join members o on o.id=$3 and o.status='active' join members v on v.id=$4 and v.status='active'
 where s.id=$1 and s.acceptance_status in ('none','rejected') and exists(select from acceptance_targets t
 join acceptance_plans p on p.anchor_id=t.anchor_id where t.cycle_id=s.id and t.mandatory and p.condition_days>0
 and $8::text::date between current_date and current_date+p.condition_days)
 on conflict (tenant_id,cycle_id,defect_id) do update set owner_id=$3,verifier_id=$4,rationale=$5,workaround=$6,
 target_version=$7,due_on=$8::text::date,notice_level=0,renewed=acceptance_conditions.renewed+1 where acceptance_conditions.closed_at is null`,
		id, c.Defect, c.Owner, c.Verifier, c.Rationale, c.Workaround, c.Version, c.Due)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return planError(ctx)
	}
	return nil
}

func closeCondition(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, c Condition) error {
	if strings.TrimSpace(c.Evidence) == "" || !engine.IsUUID(c.ID) {
		return planError(ctx)
	}
	if err := planAudit(ctx, tx, a, id, "testing.condition.close", c.Reason); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `update acceptance_conditions c set evidence=$4,closed_at=now() from test_defects d
 where c.id=$1 and c.cycle_id=$2 and c.closed_at is null and d.id=c.defect_id and not d.open and (c.verifier_id=$3 or $5)
 and exists(select from test_sets s where s.id=c.cycle_id and s.acceptance_status='signed')
 and (exists(select from shared_defects b where b.element_id=d.element_id and b.stage='verified' and b.version=c.target_version)
 or exists(select from test_run_steps rs join test_runs r on r.id=rs.run_id join test_set_items i on i.test_case_id=r.test_case_id
 join test_sets s on s.id=i.test_set_id where rs.bug_id=d.element_id and i.status='passed' and s.release=c.target_version and i.last_run_at>r.started_at))`, c.ID, id, a.MemberID, c.Evidence, engine.ActsAsAdmin(a))
	if err == nil && tag.RowsAffected() != 1 {
		return planError(ctx)
	}
	return err
}

// Una riserva copre soltanto il fallimento associato a quel difetto. Non può
// trasformare un blocco, un requisito scoperto o una prova mancante in un esito positivo.
func conditionReady(ctx context.Context, tx pgx.Tx, id string, exit *ExitResult) (bool, error) {
	for _, l := range exit.Lines {
		if !l.Ok && l.Key != "failed" && l.Key != "defects_medium" {
			return false, nil
		}
	}
	var configured, ready bool
	err := tx.QueryRow(ctx, `with residuals as (
 select d.id,d.element_id,d.severity,c.due_on,c.closed_at from test_defects d
 left join acceptance_conditions c on c.defect_id=d.id and c.cycle_id=$1
 where $1=any(d.test_set_ids) and d.open
 ) select exists(select from acceptance_targets where cycle_id=$1),
 not exists(select from residuals where severity not in ('low','medium') or due_on is null or due_on<current_date or closed_at is not null)
 and not exists(select from acceptance_conditions where cycle_id=$1 and closed_at is null and due_on<current_date)
 and not exists(select from test_set_items i where i.test_set_id=$1 and (i.status in ('blocked','no_run','not_completed') or
 (i.status='failed' and not exists(select from test_runs r join test_run_steps rs on rs.run_id=r.id
 join residuals d on d.element_id=rs.bug_id where r.item_id=i.id and r.id=(select last.id from test_runs last where last.item_id=i.id
 and last.completed_at is not null order by last.completed_at desc limit 1)))))
 and not exists(select from acceptance_targets t where t.cycle_id=$1 and acceptance_uncovered(t.anchor_id))`, id).Scan(&configured, &ready)
	if err != nil {
		return false, err
	}
	if configured {
		return ready, nil
	}
	return exit.Met, nil
}

func conditionSnapshot(ctx context.Context, tx pgx.Tx, id string) (json.RawMessage, error) {
	var raw json.RawMessage
	err := tx.QueryRow(ctx, `select coalesce(json_agg(x),'[]') from (
 select d.external_id as ref,c.rationale,c.workaround,c.target_version,c.due_on,o.display_name as owner,v.display_name as verifier
 from acceptance_conditions c join members o on o.id=c.owner_id join members v on v.id=c.verifier_id
 join test_defects d on d.id=c.defect_id where (c.cycle_id=$1 or exists(select from acceptance_plans p join acceptance_targets t on t.anchor_id=p.anchor_id
 where p.anchor_id=$1 and t.mandatory and t.cycle_id=c.cycle_id and num_nonnulls(p.final_body_id,p.final_member_id)>0))
 and c.closed_at is null and d.open order by c.id)x`, id).Scan(&raw)
	return raw, err
}

func init() {
	deadlines.Register(deadlines.Source{Kind: "acceptance_condition", Label: i18n.T(i18n.It, "programs.condition"), Load: conditionDeadlines})
}
func conditionDeadlines(ctx context.Context, tx pgx.Tx, a engine.Actor, today time.Time) ([]deadlines.Item, error) {
	if a.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select c.id::text,d.external_id,d.summary,c.due_on,c.owner_id::text,o.display_name,s.id::text
 from acceptance_conditions c join test_sets s on s.id=c.cycle_id join members o on o.id=c.owner_id
 join elements e on e.id=s.project_element_id and conf_viewer_ok(e.confidential_root_id)
 join test_defects d on d.id=c.defect_id where s.acceptance_status='signed' and c.closed_at is null
 and ($2 or c.owner_id=$1 or c.verifier_id=$1 or s.acceptance_signed_by=$1 or (c.due_on<current_date and exists(
 select from acceptance_targets t join program_duties($1) a on a.program_id=t.program_id and a.duty='coordinate'
 join org_units w on w.id=t.program_id where t.cycle_id=c.cycle_id and w.manager_id=$1)))`, a.MemberID, engine.ActsAsAdmin(a))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (deadlines.Item, error) {
		var id, key, title, owner, name, cycle string
		var due time.Time
		err := row.Scan(&id, &key, &title, &due, &owner, &name, &cycle)
		it := deadlines.DueItem("acceptance_condition", id, key, title, due, today)
		it.OwnerID, it.Owner, it.Ref = owner, name, cycle
		return it, err
	})
}

func (s *Service) prepareCondition(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, c Condition) error {
	var project, status string
	var renew bool
	err := tx.QueryRow(ctx, `select project_element_id::text,acceptance_status,exists(select from acceptance_conditions
 where cycle_id=$1 and defect_id=$2 and closed_at is null) from test_sets where id=$1 and project_element_id is not null for update`, id, c.Defect).Scan(&project, &status, &renew)
	if err != nil {
		return planError(ctx)
	}
	if _, err = s.eng.Get(ctx, tx, a, project); err != nil {
		return err
	}
	if renew && (status == AcceptSigned || status == AcceptRequested) {
		return s.decayAcceptance(ctx, tx, a, id, c.Defect)
	}
	return nil
}

// Il firmatario può non leggere il backlog. Ricalcoliamo i criteri dal punto
// di vista di chi ha presentato il ciclo. Il punto di ripristino isola la
// visibilità e all'esterno esce soltanto l'esito della verifica.
func (s *Service) verifyDecision(ctx context.Context, tx pgx.Tx, id, request string) error {
	check, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = check.Rollback(ctx) }()
	var viewer string
	err = check.QueryRow(ctx, `select set_config('app.viewer',m.id::text,true) from approval_requests r
 join members m on m.id=r.requested_by and m.status='active'
 where r.id=$1 and (m.access_until is null or m.access_until>now())`, request).Scan(&viewer)
	if err != nil {
		return planError(ctx)
	}
	exit, err := s.CycleExit(ctx, check, id)
	if err != nil {
		return err
	}
	ready, err := conditionReady(ctx, check, id, exit)
	if err != nil {
		return err
	}
	if !ready {
		return planError(ctx)
	}
	var pending bool
	err = check.QueryRow(ctx, `select exists(select from acceptance_plans p cross join lateral acceptance_gaps(p.anchor_id) g
 join acceptance_targets t on t.program_id=g.program_id and t.anchor_id=$1 where p.anchor_id=$1 and t.cycle_id is distinct from $1
 and num_nonnulls(p.final_body_id,p.final_member_id)>0)`, id).Scan(&pending)
	if err != nil {
		return err
	}
	if pending {
		return planError(ctx)
	}
	return check.Rollback(ctx)
}
