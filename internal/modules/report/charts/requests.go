package charts

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/internal/reportsql"
)

// Chart calcola un grafico sulle richieste aperte che la persona può aprire.
func (s *Service) Chart(ctx context.Context, tx pgx.Tx, actor engine.Actor, spec Spec) (*Data, error) {
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	c, err := s.Clock(ctx, tx)
	if err != nil {
		return nil, err
	}
	q := reportsql.New(tx)
	ids, err := q.OpenRequestIDs(ctx)
	if err != nil {
		return nil, err
	}
	if ids, err = s.Eng.VisibleElementIDs(ctx, tx, actor, ids); err != nil {
		return nil, err
	}
	rows, err := q.ChartRequests(ctx, reportsql.ChartRequestsParams{Timezone: c.Loc.String(), WithTeams: spec.By == ByTeam, Ids: ids})
	if err != nil {
		return nil, err
	}
	var phases []string
	if spec.By == ByPhase {
		t, err := engine.LoadType(ctx, tx, core.RequestType)
		if err != nil {
			return nil, err
		}
		for _, st := range t.States {
			phases = append(phases, st.Name)
		}
	}
	return summarize(rows, spec, phases, c.Today), nil
}

// groupOf dice in quale gruppo cade una riga; i mesi troppo vecchi stanno insieme.
func groupOf(r reportsql.ChartRequestsRow, by, firstMonth string) (key, label string) {
	switch by {
	case ByPhase:
		return r.Phase, r.Phase
	case ByTeam:
		return r.TeamID, r.TeamName
	case ByUnit:
		return r.UnitID, r.UnitName
	}
	if r.Month < firstMonth {
		return EarlierMonths, ""
	}
	return r.Month, ""
}

// summarize raggruppa le righe già limitate a ciò che la persona vede. Una richiesta che tocca più team
// ha più righe: conta in ognuno dei suoi team e una volta sola nel totale.
func summarize(rows []reportsql.ChartRequestsRow, spec Spec, phases []string, today time.Time) *Data {
	first := MonthStart(today)
	entries := make([]Entry, 0, len(rows))
	for _, r := range rows {
		e := Entry{Item: itemOf(r, spec), Filter: Option{Key: r.UnitID, Label: r.UnitName}, Num: 1}
		e.Key, e.Label = groupOf(r, spec.By, first)
		switch spec.Measure {
		case MeasureBudget:
			e.Num = float64(r.BudgetCents)
		case MeasureAge:
			e.Num = float64(r.AgeDays)
		}
		e.Rank = e.Value
		entries = append(entries, e)
	}
	return collect(entries, spec, layout{order: phases, floor: first, last: today.Format(monthFormat)})
}

// itemOf è la richiesta nell'elenco: il valore è il suo budget o da quanti giorni è aperta; la nota dice
// la fase, o l'unità quando si raggruppa già per fase.
func itemOf(r reportsql.ChartRequestsRow, spec Spec) Item {
	it := Item{ID: r.ID, Ref: r.Ref, Title: r.Title, Note: r.Phase, Value: float64(r.AgeDays)}
	if spec.By == ByPhase {
		it.Note = r.UnitName
	}
	if spec.Measure == MeasureBudget {
		it.Value = float64(r.BudgetCents)
	}
	return it
}
