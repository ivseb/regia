package testmgmt

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"regia/internal/engine"
	"slices"
)

// Il permesso locale vale per la singola operazione sul caso assegnato.
// La verifica viene ripetuta anche se l'esecuzione era già aperta.
func runActor(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, byRun bool) (engine.Actor, error) {
	if a.Has(PermWrite) && a.Has(PermExecute) {
		return a, nil
	}
	var assigned, local, free bool
	err := tx.QueryRow(ctx, `select coalesce(i.assignee_id=$2,false),exists(
 select from acceptance_targets t join program_duties($2) d on t.program_id=d.program_id
 where t.cycle_id=i.test_set_id and d.duty in ('test','business','coordinate')),
 i.assignee_id is null and not exists(select from acceptance_targets where cycle_id=i.test_set_id)
 from test_set_items i where i.id=case when $3 then (select item_id from test_runs where id::text=$1) else
 (select id from test_set_items where id::text=$1) end`, id, a.MemberID, byRun).Scan(&assigned, &local, &free)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, engine.ErrForbidden
	}
	if err != nil {
		return a, err
	}
	if a.Has(PermExecute) && (assigned || free) {
		return a, nil
	}
	if assigned && local {
		a.Permissions = append(slices.Clone(a.Permissions), PermExecute, "element.read")
		return a, nil
	}
	return a, engine.ErrForbidden
}

// Il testo dei passi e le note del tecnico rimangono nel piano dei test.
// Con l'area si condivide la sola segnalazione sul medesimo elemento.
func shareStepBug(ctx context.Context, tx pgx.Tx, a engine.Actor, v *RunView, bug *engine.Element, st RunStep) error {
	if v.Cycle == nil || v.ItemID == nil || bug.Confidential {
		return nil
	}
	_, err := tx.Exec(ctx, `insert into shared_defects(tenant_id,element_id,program_id,application_id,team_id,reporter_id,request_id,ref,headline,observed,expected,impact,urgency,severity,origin,version,environment)
 select app_tenant(),d.element_id,x.program_id,x.application_id,x.team_id,$3,gen_random_uuid(),b.ref,b.title,$4,$5,'','',
 case when d.severity in ('high','critical','medium','low') then d.severity else 'high' end,'acceptance',s.release,s.environment
 from test_sets s join program_applications x on x.application_id=s.application_element_id
 join org_units t on t.id=x.team_id and not t.archived
 join elements b on b.id=$1 and b.space_id=t.space_id
 join test_defects d on d.element_id=b.id
 join test_set_items i on i.id=$6 and i.test_set_id=s.id
 join elements e on e.id=i.test_case_id and e.confidential_root_id is null
 join elements pr on pr.id=s.project_element_id and pr.confidential_root_id is null
 join elements app on app.id=x.application_id and app.confidential_root_id is null
 join acceptance_targets at on at.cycle_id=s.id and at.program_id=x.program_id
 join program_duties($3) g on g.program_id=x.program_id and g.duty in ('business','test','coordinate')
 where s.id=$2 and s.cycle_kind='acceptance' order by x.program_id limit 1
 on conflict do nothing`, bug.ID, v.Cycle.ID, a.MemberID, st.Actual, st.Expected, *v.ItemID)
	if err != nil {
		return err
	}
	return trackStepBug(ctx, tx, a, v, bug.ID)
}

func trackStepBug(ctx context.Context, tx pgx.Tx, a engine.Actor, v *RunView, bug string) error {
	if v.Cycle == nil || v.ItemID == nil {
		return nil
	}
	_, err := tx.Exec(ctx, `update test_defects set test_set_ids=array_append(test_set_ids,$2::uuid) where element_id=$1 and not $2=any(test_set_ids)`, bug, v.Cycle.ID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `insert into defect_checks(tenant_id,element_id,member_id,item_id)
 select app_tenant(),d.element_id,coalesce(i.assignee_id,$2),i.id from shared_defects d
 join test_set_items i on i.id=$3 where d.element_id=$1 and not d.hidden on conflict do nothing`, bug, a.MemberID, *v.ItemID)
	if err != nil {
		return err
	}
	return checkCycleUnlocked(ctx, tx, v.Cycle.ID)
}

func checkCycleUnlocked(ctx context.Context, tx pgx.Tx, id string) error {
	var locked bool
	err := tx.QueryRow(ctx, "select acceptance_status in ('requested','signed') from test_sets where id=$1 for update", id).Scan(&locked)
	if err == nil && locked {
		return engine.ErrConflict
	}
	return err
}
