package funds

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/funds/internal/fundsql"
)

// maxPeriods è il numero più alto di periodi in un esercizio.
const maxPeriods = 24

// ReleasePeriod è un intervallo dell'esercizio, estremi compresi, in cui si sblocca una rata di ogni progetto.
type ReleasePeriod struct {
	StartsOn string `json:"starts_on"`
	EndsOn   string `json:"ends_on"`

	start, end time.Time
}

func newPeriod(start, end time.Time) ReleasePeriod {
	return ReleasePeriod{StartsOn: start.Format(time.DateOnly), EndsOn: end.Format(time.DateOnly), start: start, end: end}
}

// ReleasePlan sono i periodi di sblocco di un esercizio. Suggested sono quelli dell'esercizio prima spostati in questo, se
// questo non ne ha.
type ReleasePlan struct {
	YearID    string          `json:"year_id"`
	Year      string          `json:"year"`
	StartDate string          `json:"start_date"`
	EndDate   string          `json:"end_date"`
	Periods   []ReleasePeriod `json:"periods"`
	Suggested []ReleasePeriod `json:"suggested"`
}

func releasePlan(ctx context.Context, q *fundsql.Queries, y fundsql.YearRow) (ReleasePlan, error) {
	out := ReleasePlan{YearID: y.ID, Year: y.Name, StartDate: y.StartDate.Format(time.DateOnly), EndDate: y.EndDate.Format(time.DateOnly),
		Periods: []ReleasePeriod{}, Suggested: []ReleasePeriod{}}
	all, err := periodsByYear(ctx, q)
	if err != nil {
		return out, err
	}
	if own := all[y.ID]; len(own) > 0 {
		out.Periods = own
		return out, nil
	}
	rows, err := q.SuggestedPeriods(ctx, y.ID)
	for _, r := range rows {
		out.Suggested = append(out.Suggested, newPeriod(r.StartsOn, r.EndsOn))
	}
	return out, err
}

// periodsByYear legge i periodi di ogni esercizio, in ordine di inizio.
func periodsByYear(ctx context.Context, q *fundsql.Queries) (map[string][]ReleasePeriod, error) {
	rows, err := q.ReleasePeriods(ctx)
	out := map[string][]ReleasePeriod{}
	for _, r := range rows {
		out[r.YearID] = append(out[r.YearID], newPeriod(r.StartsOn, r.EndsOn))
	}
	return out, err
}

// SavePeriods riscrive i periodi di sblocco di un esercizio. Un esercizio senza periodi dà subito tutti i soldi approvati.
// Le rate non ancora sbloccate seguono i periodi nuovi.
func (s *Service) SavePeriods(ctx context.Context, tx pgx.Tx, a engine.Actor, yearID string, in []ReleasePeriod) (*ReleasePlan, error) {
	if err := may(a, nil); err != nil {
		return nil, err
	}
	q := fundsql.New(tx)
	y, err := q.Year(ctx, yearID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	list, err := checkPeriods(in, y)
	if err != nil {
		return nil, err
	}
	if err := q.ClearReleasePeriods(ctx, y.ID); err != nil {
		return nil, err
	}
	for _, p := range list {
		if err := q.AddReleasePeriod(ctx, fundsql.AddReleasePeriodParams{FiscalYearID: y.ID, StartsOn: p.start, EndsOn: p.end}); err != nil {
			return nil, err
		}
	}
	if err := logged(ctx, tx, a, "budget.release_periods", "fiscal_year", y.ID, struct {
		Year    string          `json:"year"`
		Periods []ReleasePeriod `json:"periods"`
	}{y.Name, list}); err != nil {
		return nil, err
	}
	out, err := releasePlan(ctx, q, y)
	return &out, err
}

// checkPeriods legge le date e le mette in ordine: ogni periodo sta nell'esercizio, finisce dopo l'inizio e comincia in un
// giorno suo. Due periodi possono toccarsi o sovrapporsi: come organizzarli lo decide chi li gestisce.
func checkPeriods(in []ReleasePeriod, y fundsql.YearRow) ([]ReleasePeriod, error) {
	if len(in) > maxPeriods {
		return nil, engine.InvalidParam("validation.finance.release_periods_max", "periods", "max", maxPeriods, "al massimo %d periodi in un anno", maxPeriods)
	}
	out := make([]ReleasePeriod, len(in))
	for i, p := range in {
		start, err1 := time.Parse(time.DateOnly, p.StartsOn)
		end, err2 := time.Parse(time.DateOnly, p.EndsOn)
		switch {
		case err1 != nil || err2 != nil:
			return nil, engine.InvalidCode("validation.finance.release_period_dates", "periods", "ogni periodo ha un giorno di inizio e uno di fine")
		case end.Before(start):
			return nil, engine.InvalidCode("validation.finance.release_period_order", "periods", "un periodo non può finire prima di cominciare")
		case start.Before(y.StartDate) || end.After(y.EndDate):
			return nil, engine.InvalidParam("validation.finance.release_period_outside", "periods", "year", y.Name, "i periodi stanno dentro l'esercizio %s", y.Name)
		}
		out[i] = newPeriod(start, end)
	}
	slices.SortFunc(out, func(x, y ReleasePeriod) int { return x.start.Compare(y.start) })
	for i := 1; i < len(out); i++ {
		if out[i].start.Equal(out[i-1].start) {
			return nil, engine.InvalidCode("validation.finance.release_period_same", "periods", "due periodi cominciano lo stesso giorno")
		}
	}
	return out, nil
}
