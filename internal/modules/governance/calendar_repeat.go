package governance

import (
	"slices"
	"strings"
	"time"

	"regia/internal/engine"
)

// maxSeries è quante sedute può avere una serie: poco più di un anno di sedute settimanali.
const maxSeries = 60

// CalendarRepeat dice ogni quanto si ripete la seduta e fino a quando.
type CalendarRepeat struct {
	// Every: week, two_weeks oppure month. Ogni mese vuol dire lo stesso giorno della settimana nella stessa
	// posizione («il primo mercoledì»): è come si fissano le sedute di un comitato.
	Every string `json:"every"`
	Until string `json:"until"` // ultimo giorno compreso, AAAA-MM-GG
}

func (r *CalendarRepeat) check() error {
	r.Every, r.Until = strings.TrimSpace(r.Every), strings.TrimSpace(r.Until)
	if !slices.Contains([]string{"week", "two_weeks", "month"}, r.Every) {
		return engine.InvalidValue("repeat", "scegli ogni quanto si ripete: ogni settimana, ogni due settimane o ogni mese")
	}
	if _, err := time.Parse(time.DateOnly, r.Until); err != nil {
		return engine.DateInvalid("until", "data non valida, formato AAAA-MM-GG")
	}
	return nil
}

// days elenca i giorni della serie, dal primo compreso.
func (r *CalendarRepeat) days(first time.Time) ([]time.Time, error) {
	until, err := time.Parse(time.DateOnly, r.Until)
	if err != nil {
		return nil, engine.DateInvalid("until", "data non valida, formato AAAA-MM-GG")
	}
	if !until.After(first) {
		return nil, engine.InvalidCode("validation.calendar.until_before_start", "until", "la serie deve finire dopo la prima seduta")
	}
	var out []time.Time
	for i := 0; ; i++ {
		d := r.nth(first, i)
		if d.After(until) {
			return out, nil
		}
		if len(out) == maxSeries {
			return nil, engine.InvalidCode("validation.calendar.series_too_long", "until", "una serie ha al massimo 60 sedute: scegli una data più vicina")
		}
		out = append(out, d)
	}
}

func (r *CalendarRepeat) nth(first time.Time, i int) time.Time {
	switch r.Every {
	case "two_weeks":
		return first.AddDate(0, 0, 14*i)
	case "month":
		return sameWeekdayOfMonth(first, i)
	default:
		return first.AddDate(0, 0, 7*i)
	}
}

// sameWeekdayOfMonth è lo stesso giorno della settimana, nella stessa posizione, i mesi dopo. Il quinto non c'è in
// tutti i mesi: vale come l'ultimo.
func sameWeekdayOfMonth(first time.Time, months int) time.Time {
	week := (first.Day() - 1) / 7
	start := time.Date(first.Year(), first.Month()+time.Month(months), 1, 0, 0, 0, 0, time.UTC)
	d := start.AddDate(0, 0, (int(first.Weekday())-int(start.Weekday())+7)%7+7*week)
	if d.Month() != start.Month() {
		d = d.AddDate(0, 0, -7)
	}
	return d
}
