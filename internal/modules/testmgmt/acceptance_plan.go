package testmgmt

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/platform/audit"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
	"strings"
)

type Target struct {
	Program   string `json:"program"`
	Cycle     string `json:"cycle"`
	Signer    string `json:"signer"`
	Mandatory bool   `json:"mandatory"`
}
type AcceptancePlan struct {
	WarningDays  *int     `json:"warning_days"`
	Revision     int      `json:"revision"`
	Targets      []Target `json:"targets"`
	Requirements []string `json:"requirements"`
	FinalMember  string   `json:"final_member"`
	FinalBody    string   `json:"final_body"`
	Days         int      `json:"days"`
	Reason       string   `json:"reason"`
}

func planError(ctx context.Context) error {
	return engine.InvalidCode("validation.programs.conditions", "plan", "%s", i18n.Tc(ctx, "programs.conditions"))
}
func (p AcceptancePlan) valid(id string) bool {
	if p.WarningDays != nil && (*p.WarningDays < 0 || *p.WarningDays > 365) {
		return false
	}
	if !engine.IsUUID(id) || p.Days < 0 || p.Days > 365 || len(p.Targets) > 100 || len(p.Requirements) > 500 {
		return false
	}
	if p.FinalMember != "" && (!engine.IsUUID(p.FinalMember) || p.FinalBody != "") {
		return false
	}
	if p.FinalBody != "" && !engine.IsUUID(p.FinalBody) {
		return false
	}
	return p.validTargets(id)
}
func (p AcceptancePlan) validTargets(id string) bool {
	seen := map[string]bool{}
	cycles := map[string]bool{}
	anchor := false
	for _, t := range p.Targets {
		if seen[t.Program] || !engine.IsUUID(t.Program) || !engine.IsUUID(t.Signer) || t.Cycle != "" && !engine.IsUUID(t.Cycle) {
			return false
		}
		if t.Mandatory && t.Signer == p.FinalMember {
			return false
		}
		// Un parere sullo stesso ciclo di una firma obbligatoria ne erediterebbe l’esito.
		if t.Cycle != "" {
			if required, ok := cycles[t.Cycle]; ok && required != t.Mandatory {
				return false
			}
			cycles[t.Cycle] = t.Mandatory
		}
		seen[t.Program] = true
		anchor = anchor || t.Mandatory && t.Cycle == id
	}
	return anchor
}
func planAudit(ctx context.Context, tx pgx.Tx, a engine.Actor, id, action, reason string) error {
	if reason == "" {
		reason = engine.ByAdminReasonOf(ctx)
	}
	if engine.ActsAsAdmin(a) && strings.TrimSpace(reason) == "" {
		return engine.ErrByAdminReason("")
	}
	return audit.Append(ctx, tx, audit.Event{ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP, Action: action, EntityType: "test_cycle", EntityID: id, Payload: map[string]any{"reason": reason}})
}

func (s *Service) SavePlan(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, p AcceptancePlan) error {
	if !a.Has(PermWrite) && !engine.ActsAsAdmin(a) {
		return engine.ErrForbidden
	}
	if !p.valid(id) {
		return planError(ctx)
	}
	if err := planAudit(ctx, tx, a, id, "testing.acceptance.plan", p.Reason); err != nil {
		return err
	}
	var project string
	err := tx.QueryRow(ctx, `select project_element_id from test_sets where id=$1 and origin='native' and cycle_kind='acceptance'
 and application_element_id is not null and release<>'' and project_element_id is not null for update`, id).Scan(&project)
	if err != nil {
		return planError(ctx)
	}
	if _, err = s.eng.Get(ctx, tx, a, project); err != nil {
		return err
	}
	if handled, err := fillMissingCycles(ctx, tx, id, p); err != nil || handled {
		return err
	}
	tag, err := tx.Exec(ctx, `insert into acceptance_plans(tenant_id,anchor_id,final_member_id,final_body_id,condition_days,warning_days)
 select app_tenant(),$1,$2,$3,$4,coalesce($6,7) where ($5::int=0 or exists(select from acceptance_plans where anchor_id=$1 and revision=$5))
 and exists(select from test_sets where id=$1 and acceptance_status in ('none','rejected'))
 on conflict(tenant_id,anchor_id) do update set delegated=false,warning_days=excluded.warning_days, final_member_id=$2,final_body_id=$3,condition_days=$4,revision=acceptance_plans.revision+1
 where acceptance_plans.revision=$5`, id, sqlval.Nullable(p.FinalMember), sqlval.Nullable(p.FinalBody), p.Days, p.Revision, p.WarningDays)
	if err != nil {
		return planError(ctx)
	}
	if tag.RowsAffected() != 1 {
		return engine.ErrConflict
	}
	if _, err = tx.Exec(ctx, "delete from acceptance_targets where anchor_id=$1", id); err != nil {
		return err
	}
	for _, t := range p.Targets {
		if err = assignTarget(ctx, tx, id, t); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, "delete from acceptance_requirements where anchor_id=$1", id); err != nil {
		return err
	}
	for _, ref := range p.Requirements {
		el, err := s.eng.Get(ctx, tx, a, strings.TrimSpace(ref))
		if err != nil || el.TypeKey != "requirement" {
			return planError(ctx)
		}
		if _, err = tx.Exec(ctx, "insert into acceptance_requirements values(app_tenant(),$1,$2) on conflict do nothing", id, el.ID); err != nil {
			return err
		}
	}
	return nil
}

func assignTarget(ctx context.Context, tx pgx.Tx, id string, t Target) error {
	tag, err := tx.Exec(ctx, `insert into acceptance_targets(tenant_id,anchor_id,program_id,cycle_id,signer_id,mandatory)
 select app_tenant(),a.id,w.id,$3,m.id,$5 from test_sets a join org_units w on w.id=$2 and w.kind='program' and not w.archived
 join members m on m.id=$4 and m.status='active' where a.id=$1 and ($3::uuid is null or exists(
 select from test_sets s where s.id=$3 and s.project_element_id=a.project_element_id and s.application_element_id=a.application_element_id
 and lower(s.release)=lower(a.release) and s.change_number=a.change_number and s.cycle_kind='acceptance' and s.origin='native'
 and s.acceptance_status in ('none','rejected') and not exists(select from acceptance_targets where cycle_id=s.id and anchor_id<>a.id)))`, id, t.Program, sqlval.Nullable(t.Cycle), t.Signer, t.Mandatory)
	if err != nil || tag.RowsAffected() != 1 {
		return planError(ctx)
	}
	return nil
}

func (s *Service) AcceptancePlan(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (json.RawMessage, error) {
	if !a.Has(PermWrite) && !engine.ActsAsAdmin(a) {
		return nil, engine.ErrForbidden
	}
	v, err := s.cycleRow(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if v.Project == nil {
		return nil, engine.ErrNotFound
	}
	if _, err = s.eng.Get(ctx, tx, a, v.Project.ID); err != nil {
		return nil, err
	}
	var raw json.RawMessage
	err = tx.QueryRow(ctx, `with anchor as (select coalesce((select anchor_id from acceptance_targets where cycle_id=$1 limit 1),$1::uuid) id)
 select json_build_object('anchor',a.id,'revision',coalesce(p.revision,0),'days',coalesce(p.condition_days,0),'warning_days',coalesce(p.warning_days,7),
 'final_member',coalesce(p.final_member_id::text,''),'final_body',coalesce(p.final_body_id::text,''),
 'programs',array(select json_build_object('id',id,'name',name,'owner',manager_id) from org_units where kind='program' and not archived order by name),
 'members',array(select json_build_object('id',id,'name',display_name) from members where status='active' order by display_name),
 'bodies',array(select json_build_object('id',id,'name',name) from governance_bodies where not archived order by name),
 'cycles',array(select json_build_object('id',s.id,'name',s.name) from test_sets s where s.project_element_id=a.project_element_id
 and s.application_element_id=a.application_element_id and lower(s.release)=lower(a.release) and s.change_number=a.change_number
 and s.cycle_kind='acceptance' and s.origin='native' order by s.name),
 'targets',array(select json_build_object('program',t.program_id,'signer',t.signer_id,'mandatory',t.mandatory,'cycle',coalesce(t.cycle_id::text,''),
 'status',coalesce(s.acceptance_status,'missing')) from acceptance_targets t left join test_sets s on s.id=t.cycle_id where t.anchor_id=a.id order by t.program_id),
 'requirements',array(select e.ref from acceptance_requirements q join elements e on e.id=q.requirement_id where q.anchor_id=a.id),
 'uncovered',acceptance_uncovered(a.id),
 'defects',array(select json_build_object('id',d.id,'name',d.summary) from test_defects d where $1=any(d.test_set_ids) and d.open and severity in ('medium','low')),
 'conditions',array(select json_build_object('id',c.id,'name',d.summary,'owner',c.owner_id,'verifier',c.verifier_id,'due',c.due_on,'closed',c.closed_at is not null,'rationale',c.rationale,'target',c.target_version)
 from acceptance_conditions c join test_defects d on d.id=c.defect_id where c.cycle_id=$1))
 from anchor v join test_sets a on a.id=v.id left join acceptance_plans p on p.anchor_id=a.id`, id).Scan(&raw)
	return raw, err
}

// Se più direzioni condividono il ciclo, il motore esige la decisione di
// ciascun titolare. L'eventuale firma finale segue le decisioni dei singoli cicli.
func (s *Service) openAcceptance(ctx context.Context, tx pgx.Tx, a engine.Actor, project *engine.Element, id, label string) (string, error) {
	var anchor, final, body string
	var signers []string
	var blocked bool
	err := tx.QueryRow(ctx, `select p.anchor_id::text,coalesce(p.final_member_id::text,''),coalesce(p.final_body_id::text,''),
 array(select distinct t.signer_id::text from acceptance_targets t where t.cycle_id=$1 and (t.mandatory or not exists(select from acceptance_targets r where r.cycle_id=$1 and r.mandatory)) order by 1),
 acceptance_uncovered(p.anchor_id) or (p.anchor_id=$1 and (p.final_member_id is not null or p.final_body_id is not null) and
 exists(select from acceptance_gaps(p.anchor_id) g join acceptance_targets t on t.anchor_id=p.anchor_id and t.program_id=g.program_id where t.cycle_id is distinct from $1))
 from acceptance_plans p join acceptance_targets x on x.anchor_id=p.anchor_id where x.cycle_id=$1 limit 1`, id).Scan(&anchor, &final, &body, &signers, &blocked)
	if errors.Is(err, pgx.ErrNoRows) {
		return s.ap.OpenSubjectWith(ctx, tx, a, project, SubjectAcceptance, StageAcceptance, label, approval.Facts{})
	}
	if err != nil {
		return "", err
	}
	if blocked || len(signers) == 0 {
		return "", planError(ctx)
	}
	var steps []approval.Step
	for _, m := range signers {
		steps = append(steps, approval.Step{Approvers: []approval.Approver{{Member: m}}})
	}
	if anchor == id && (final != "" || body != "") {
		steps = append(steps, approval.Step{Approvers: []approval.Approver{{Member: final, Body: body}}})
	}
	return s.ap.OpenSubjectRule(ctx, tx, a, project, SubjectAcceptance, label, 0, approval.Rule{Steps: steps})
}

// Dopo la prima richiesta si possono solo associare i cicli ancora mancanti.
// Le decisioni già prese non si trasferiscono a un nuovo perimetro.
func fillMissingCycles(ctx context.Context, tx pgx.Tx, id string, p AcceptancePlan) (bool, error) {
	var locked bool
	err := tx.QueryRow(ctx, `select exists(select from acceptance_targets t join test_sets s on s.id=t.cycle_id
 where t.anchor_id=$1 and s.acceptance_status in ('signed','requested'))`, id).Scan(&locked)
	if err != nil || !locked {
		return false, err
	}
	tag, err := tx.Exec(ctx, `update acceptance_plans set revision=revision+1 where anchor_id=$1 and revision=$2
 and final_member_id is not distinct from $3 and final_body_id is not distinct from $4 and condition_days=$5 and warning_days=coalesce($8,7)
 and (select count(*) from acceptance_targets where anchor_id=$1)=$6
 and array(select e.ref::text from acceptance_requirements q join elements e on e.id=q.requirement_id where q.anchor_id=$1 order by 1)
 =array(select unnest($7::text[]) order by 1)`, id, p.Revision, sqlval.Nullable(p.FinalMember), sqlval.Nullable(p.FinalBody), p.Days, len(p.Targets), p.Requirements, p.WarningDays)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() != 1 {
		return false, engine.ErrConflict
	}
	added := false
	for _, t := range p.Targets {
		var cycle string
		err := tx.QueryRow(ctx, `select coalesce(cycle_id::text,'') from acceptance_targets where anchor_id=$1 and program_id=$2 and signer_id=$3 and mandatory=$4`, id, t.Program, t.Signer, t.Mandatory).Scan(&cycle)
		if err != nil || cycle != "" && cycle != t.Cycle {
			return false, engine.ErrConflict
		}
		if cycle == t.Cycle {
			continue
		}
		if _, err = tx.Exec(ctx, "delete from acceptance_targets where anchor_id=$1 and program_id=$2", id, t.Program); err != nil {
			return false, err
		}
		if err = assignTarget(ctx, tx, id, t); err != nil {
			return false, err
		}
		added = true
	}
	if !added {
		return false, engine.ErrConflict
	}
	return true, nil
}
