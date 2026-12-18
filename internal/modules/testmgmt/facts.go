package testmgmt

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/sqlval"
)

// Fatti sui test per i cancelli di fase (e le condizioni delle regole) sul progetto e sui suoi work package.
const (
	ProjectType     = "project"
	WorkPackageType = "work_package"
)

func registerFacts(eng *engine.Service) {
	s := &Service{eng: eng}
	eng.Facts(ProjectType, func(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
		return s.setTestFacts(ctx, tx, el.ID, "", f)
	})
	eng.Facts(WorkPackageType, func(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
		var project, app *string
		err := tx.QueryRow(ctx, `select project_id::text, application_id::text from ext_work_package where element_id = $1`, el.ID).Scan(&project, &app)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && project == nil) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.setTestFacts(ctx, tx, *project, sqlval.Deref(app), f)
	})
	facts := []engine.FactInfo{
		{Key: "acceptance_signed", Name: "Accettazione del business firmata", Kind: "bool", Values: []string{"sì", "no"}},
		{Key: "cycles_criteria_unmet", Name: "Cicli di test aperti con i criteri di uscita non soddisfatti", Kind: "number", Example: "0"},
		{Key: "open_failed_tests", Name: "Casi falliti nei cicli di test aperti", Kind: "number", Example: "0"},
	}
	eng.DescribeFacts(ProjectType, facts...)
	eng.DescribeFacts(WorkPackageType, facts...)
}

// setTestFacts calcola i fatti dei cicli del progetto, limitati a un'applicazione se indicata.
func (s *Service) setTestFacts(ctx context.Context, tx pgx.Tx, projectID, appID string, f engine.Facts) error {
	var total, signed int
	if err := tx.QueryRow(ctx, `with planned as (
 select s.application_element_id,s.release,p.anchor_id,not acceptance_uncovered(p.anchor_id)
 and not exists(select from acceptance_gaps(p.anchor_id)) as ok
 from acceptance_plans p join test_sets s on s.id=p.anchor_id where s.project_element_id=$1 and ($2='' or s.application_element_id::text=$2))
 select count(*), count(*) filter (where ok) from (select ok from planned union all select acceptance_status='signed' from (
			select distinct on (coalesce(application_element_id::text, ''), lower(release)) acceptance_status
			from test_sets s where not exists(select from planned p where p.application_element_id=s.application_element_id and lower(p.release)=lower(s.release)) and origin = 'native' and cycle_kind = 'acceptance' and project_element_id = $1
			  and ($2 = '' or application_element_id is null or application_element_id::text = $2)
			order by coalesce(application_element_id::text, ''), lower(release), first_seen_at desc) l) z`, projectID, appID).Scan(&total, &signed); err != nil {
		return err
	}
	f.Set("acceptance_signed", total > 0 && signed == total)
	var failed int
	if err := tx.QueryRow(ctx, `select count(*) from test_set_items i join test_sets s on s.tenant_id = i.tenant_id and s.id = i.test_set_id
		where s.origin = 'native' and s.status = 'open' and s.project_element_id = $1 and i.status = 'failed'
		  and ($2 = '' or s.application_element_id is null or s.application_element_id::text = $2)`, projectID, appID).Scan(&failed); err != nil {
		return err
	}
	f.Set("open_failed_tests", float64(failed))
	rows, err := tx.Query(ctx, `select id::text from test_sets where origin = 'native' and status = 'open' and project_element_id = $1
		and ($2 = '' or application_element_id is null or application_element_id::text = $2) order by first_seen_at limit 50`, projectID, appID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	unmet := 0
	for _, id := range ids {
		r, err := s.CycleExit(ctx, tx, id)
		if err != nil {
			return err
		}
		if !r.Met {
			unmet++
		}
	}
	f.Set("cycles_criteria_unmet", float64(unmet))
	return nil
}
