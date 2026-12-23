package testmgmt

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/modules"
	"regia/internal/platform/sqlval"
)

// Fatti sui test per i cancelli di fase (e le condizioni delle regole) sul progetto e sui suoi work package.
const (
	ProjectType     = "project"
	WorkPackageType = "work_package"
)

func registerFacts(eng *engine.Service) {
	s := &Service{eng: eng}
	for _, typ := range []string{ProjectType, WorkPackageType} {
		eng.FactModule(typ, modules.Testing, "acceptance_signed", "cycles_criteria_unmet", "open_failed_tests")
	}
	eng.Facts(ProjectType, func(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
		return s.setTestFacts(ctx, tx, el.ID, "", f)
	})
	eng.Facts(WorkPackageType, func(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
		scope, err := testsql.New(tx).WorkPackageScope(ctx, el.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return s.setTestFacts(ctx, tx, scope.ProjectID, sqlval.Deref(scope.ApplicationID), f)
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
	q := testsql.New(tx)
	counts, err := q.AcceptanceFactCounts(ctx, testsql.AcceptanceFactCountsParams{ProjectID: projectID, AppID: appID})
	if err != nil {
		return err
	}
	f.Set("acceptance_signed", counts.Total > 0 && counts.Signed == counts.Total)
	failed, err := q.OpenFailedItems(ctx, testsql.OpenFailedItemsParams{ProjectID: projectID, AppID: appID})
	if err != nil {
		return err
	}
	f.Set("open_failed_tests", float64(failed))
	ids, err := q.OpenCycleIDs(ctx, testsql.OpenCycleIDsParams{ProjectID: projectID, AppID: appID})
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
