package indicators

import (
	"time"

	"regia/internal/modules/report/core"
)

// Periodi degli indicatori. Le date sono giorni (UTC a mezzanotte, come clock.today): il periodo è
// l'intervallo [Start, End), con End escluso. «now» è un giorno solo: l'indicatore dà la fotografia di
// oggi, e ogni giorno aggiunge un valore all'andamento.

// Periodi ammessi.
var indicatorPeriods = []string{"month", "quarter", "year", "rolling_30", "rolling_90", "now"}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// periodOf è il periodo che contiene oggi.
func periodOf(kind string, today time.Time) core.Period {
	today = midnight(today)
	switch kind {
	case "month":
		s := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		return core.Period{Kind: kind, Start: s, End: s.AddDate(0, 1, 0)}
	case "quarter":
		m := time.Month((int(today.Month())-1)/3*3 + 1)
		s := time.Date(today.Year(), m, 1, 0, 0, 0, 0, time.UTC)
		return core.Period{Kind: kind, Start: s, End: s.AddDate(0, 3, 0)}
	case "year":
		s := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		return core.Period{Kind: kind, Start: s, End: s.AddDate(1, 0, 0)}
	case "rolling_30":
		return core.Period{Kind: kind, Start: today.AddDate(0, 0, -29), End: today.AddDate(0, 0, 1)}
	case "rolling_90":
		return core.Period{Kind: kind, Start: today.AddDate(0, 0, -89), End: today.AddDate(0, 0, 1)}
	}
	return core.Period{Kind: "now", Start: today, End: today.AddDate(0, 0, 1)}
}

// previousPeriod è il periodo di calendario precedente a quello di oggi: solo mese, trimestre e anno
// (gli altri non si «chiudono»).
func previousPeriod(kind string, today time.Time) (core.Period, bool) {
	cur := periodOf(kind, today)
	switch kind {
	case "month", "quarter", "year":
		return periodOf(kind, cur.Start.AddDate(0, 0, -1)), true
	}
	return core.Period{}, false
}
