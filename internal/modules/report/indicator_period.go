package report

import (
	"time"
)

// Periodi degli indicatori. Le date sono giorni (UTC a mezzanotte, come clock.today): il periodo è
// l'intervallo [Start, End), con End escluso. «now» è un giorno solo: l'indicatore dà la fotografia di
// oggi, e ogni giorno aggiunge un valore all'andamento.

// Periodi ammessi.
var indicatorPeriods = []string{"month", "quarter", "year", "rolling_30", "rolling_90", "now"}

// Period è un periodo di calcolo.
type Period struct {
	Kind  string
	Start time.Time
	End   time.Time // escluso
}

// Bounded dice se la misura va limitata al periodo; con «now» si conta tutto lo stato di oggi.
func (p Period) Bounded() bool { return p.Kind != "now" }

// Last è l'ultimo giorno del periodo (incluso).
func (p Period) Last() time.Time { return p.End.AddDate(0, 0, -1) }

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// periodOf è il periodo che contiene oggi.
func periodOf(kind string, today time.Time) Period {
	today = midnight(today)
	switch kind {
	case "month":
		s := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		return Period{kind, s, s.AddDate(0, 1, 0)}
	case "quarter":
		m := time.Month((int(today.Month())-1)/3*3 + 1)
		s := time.Date(today.Year(), m, 1, 0, 0, 0, 0, time.UTC)
		return Period{kind, s, s.AddDate(0, 3, 0)}
	case "year":
		s := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, time.UTC)
		return Period{kind, s, s.AddDate(1, 0, 0)}
	case "rolling_30":
		return Period{kind, today.AddDate(0, 0, -29), today.AddDate(0, 0, 1)}
	case "rolling_90":
		return Period{kind, today.AddDate(0, 0, -89), today.AddDate(0, 0, 1)}
	}
	return Period{"now", today, today.AddDate(0, 0, 1)}
}

// previousPeriod è il periodo di calendario precedente a quello di oggi: solo mese, trimestre e anno
// (gli altri non si «chiudono»).
func previousPeriod(kind string, today time.Time) (Period, bool) {
	cur := periodOf(kind, today)
	switch kind {
	case "month", "quarter", "year":
		return periodOf(kind, cur.Start.AddDate(0, 0, -1)), true
	}
	return Period{}, false
}

// storedEnd è l'ultimo giorno del periodo come lo si registra (period_end è incluso).
func (p Period) storedEnd() time.Time {
	if p.Kind == "now" {
		return p.Start
	}
	return p.Last()
}

// bounds sono gli estremi del periodo come istanti nel fuso del tenant.
func (p Period) bounds(loc *time.Location) (time.Time, time.Time) {
	at := func(d time.Time) time.Time { return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc) }
	return at(p.Start), at(p.End)
}
