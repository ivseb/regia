package architecture

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/sqlval"
)

// requestFacts: asset citati, applicazioni e team impattati, criticità massima,
// funzione critica DORA, classificazione dei dati, impatti da stimare.
func (s *Service) requestFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	q := archsql.New(tx)
	assets, err := q.CitedAssetTitles(ctx, el.ID)
	if err != nil {
		return err
	}
	f.Set("asset", toAny(assets)...)
	sum, err := q.RequestImpactSummary(ctx, el.ID)
	if err != nil {
		return err
	}
	apps, teams, classes, crit, critical, total, toEstimate := sum.Applications, sum.Teams, sum.Classes, sum.Criticality, sum.Critical, int(sum.Total), int(sum.ToEstimate)
	f.Set("applications", toAny(apps)...)
	f.Set("team", toAny(teams)...)
	f.Set("data_classification", dataFacts(classes...)...)
	if crit != nil {
		f.Set("max_criticality", *crit, critNames[*crit])
	}
	f.Set("critical_function", critical)
	f.Set("impacts", total)
	f.Set("impacts_to_estimate", toEstimate)
	return nil
}

func (s *Service) impactFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	i, err := s.ImpactView(ctx, tx, el.ID)
	if err != nil || i == nil {
		return err
	}
	f.Set("application", i.Application, i.ApplicationKey)
	f.Set("team", i.Team)
	f.Set("tipo_intervento", i.ChangeKind, changeKinds[i.ChangeKind])
	f.Set("person_days", i.EffortDays)
	if i.CostCents != nil {
		f.Set("cost", float64(*i.CostCents)/100)
	}
	if i.Criticality != nil {
		f.Set("criticality", *i.Criticality, critNames[*i.Criticality])
	}
	f.Set("critical_function", i.CriticalFunc)
	f.Set("request", i.RequestKey)
	// Classificazione dei dati dell'applicazione: serve, per esempio, alle precompilazioni
	// dei questionari di valutazione per applicazione.
	class, err := archsql.New(tx).ApplicationDataClassification(ctx, i.ApplicationID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	f.Set("data_classification", dataFacts(sqlval.Deref(class))...)
	return nil
}

func (s *Service) appFacts(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	a, err := s.Application(ctx, tx, el.ID)
	if err != nil || a == nil {
		return err
	}
	setAppFacts(f, a)
	return nil
}
func (s *Service) appPreview(ctx context.Context, tx pgx.Tx, ids []string, byID map[string]engine.Facts) error {
	rows, err := archsql.New(tx).ApplicationsByIDs(ctx, ids)
	if err != nil {
		return err
	}
	apps := applicationsFromRows(rows)
	for i := range apps {
		setAppFacts(byID[apps[i].ID], &apps[i])
	}
	return nil
}
func setAppFacts(f engine.Facts, a *Application) {
	f.Set("code", a.Code)
	if a.Criticality != nil {
		f.Set("criticality", *a.Criticality, critNames[*a.Criticality])
	}
	f.Set("critical_function", a.CriticalFunction)
	f.Set("data_classification", dataFacts(sqlval.Deref(a.DataClassification))...)
	f.Set("hosting", a.Hosting)
	f.Set("team", a.Team)
	f.Set("asset", toAny(a.Assets)...)
}

func toAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}
