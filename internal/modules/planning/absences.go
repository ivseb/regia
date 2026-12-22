package planning

import (
	"context"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/planning/internal/planboardsql"
	"regia/internal/platform/calendar"
)

// applyAbsences toglie dalla capacità di ogni settimana i giorni di assenza delle persone
// del team (migrazione 0038): un'assenza di una giornata intera pesa le ore giornaliere
// della persona per la sua allocazione nel team, una parziale le ore indicate.
func applyAbsences(ctx context.Context, tx pgx.Tx, teams []TeamLoad, idx map[string]int, from, to time.Time) error {
	rows, err := planboardsql.New(tx).TeamAbsences(ctx, planboardsql.TeamAbsencesParams{FromDate: from.Format(time.DateOnly), ToDate: to.Format(time.DateOnly)})
	if err != nil {
		return err
	}
	for _, r := range rows {
		weekly, perDayPartial, pct, aFrom, aTo := r.WeeklyHours, r.HoursPerDay, int(r.AllocationPct), r.FromDate, r.ToDate
		i, ok := idx[r.UnitID]
		if !ok || weekly == nil {
			continue
		}
		cal := teams[i].cal
		daily := *weekly / float64(cal.Nominal())
		hours := daily
		if perDayPartial != nil && *perDayPartial < daily {
			hours = *perDayPartial
		}
		days := hours * float64(pct) / 100 / 8
		start, end := calendar.Day(aFrom), calendar.Day(aTo)
		if start.Before(from) {
			start = from
		}
		if end.After(to) {
			end = to
		}
		for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
			if !cal.Workday(d) {
				continue
			}
			w := int(monday(d).Sub(monday(from)).Hours()/24) / 7
			if w < 0 || w >= len(teams[i].Weeks) {
				continue
			}
			c := teams[i].Weeks[w].Capacity - days
			teams[i].Weeks[w].Capacity = math.Max(math.Round(c*10)/10, 0)
		}
	}
	return nil
}
