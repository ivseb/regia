package engine

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// span è un intervallo di tempo [lo, hi); nil = aperto.
type span struct{ lo, hi *time.Time }

var (
	isoDayRe   = regexp.MustCompile(`^(\d{4})-(\d{1,2})-(\d{1,2})$`)
	isoMonthRe = regexp.MustCompile(`^(\d{4})-(\d{1,2})$`)
	yearRe     = regexp.MustCompile(`^(\d{4})$`)
	itDayRe    = regexp.MustCompile(`^(\d{1,2})/(\d{1,2})/(\d{4})$`)
	offsetRe   = regexp.MustCompile(`^([+-])(\d{1,4})([gdswmay])$`)
)

// dayOf interpreta una data (assoluta, parola o spostamento) come intervallo e dice se è
// uno spostamento relativo (-1 indietro, +1 avanti, 0 altrimenti). now è nel fuso del tenant.
func dayOf(raw string, now time.Time) (lo, hi time.Time, offset int, ok bool) {
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	s := strings.ToLower(strings.TrimSpace(raw))
	if lo, hi, ok := dayWord(s, today); ok {
		return lo, hi, 0, true
	}
	if lo, hi, sign, ok := dayOffset(s, today); ok {
		return lo, hi, sign, true
	}
	if lo, hi, ok := dayAbsolute(s, loc); ok {
		return lo, hi, 0, true
	}
	return time.Time{}, time.Time{}, 0, false
}

// oneDay è l'intervallo di un solo giorno che comincia a t.
func oneDay(t time.Time) (time.Time, time.Time) { return t, t.AddDate(0, 0, 1) }

// dayWord interpreta le parole (oggi, settimana, mese...) rispetto a today.
func dayWord(s string, today time.Time) (lo, hi time.Time, ok bool) {
	loc := today.Location()
	switch s {
	case "oggi", "today":
		lo, hi = oneDay(today)
		return lo, hi, true
	case "ieri", "yesterday":
		lo, hi = oneDay(today.AddDate(0, 0, -1))
		return lo, hi, true
	case "domani", "tomorrow":
		lo, hi = oneDay(today.AddDate(0, 0, 1))
		return lo, hi, true
	case "settimana", "week":
		// Settimana corrente, da lunedì.
		wd := (int(today.Weekday()) + 6) % 7
		lo = today.AddDate(0, 0, -wd)
		return lo, lo.AddDate(0, 0, 7), true
	case "mese", "month":
		lo = time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, loc)
		return lo, lo.AddDate(0, 1, 0), true
	case "anno", "year":
		lo = time.Date(today.Year(), 1, 1, 0, 0, 0, 0, loc)
		return lo, lo.AddDate(1, 0, 0), true
	}
	return lo, hi, false
}

// dayOffset interpreta uno spostamento («-7g», «+2s») e ne restituisce il segno.
func dayOffset(s string, today time.Time) (lo, hi time.Time, sign int, ok bool) {
	m := offsetRe.FindStringSubmatch(s)
	if m == nil {
		return lo, hi, 0, false
	}
	n, _ := strconv.Atoi(m[2])
	sign = 1
	if m[1] == "-" {
		sign = -1
	}
	d := today
	switch m[3] {
	case "g", "d":
		d = today.AddDate(0, 0, sign*n)
	case "s", "w":
		d = today.AddDate(0, 0, sign*n*7)
	case "m":
		d = today.AddDate(0, sign*n, 0)
	case "a", "y":
		d = today.AddDate(sign*n, 0, 0)
	}
	lo, hi = oneDay(d)
	return lo, hi, sign, true
}

// dayAbsolute interpreta le date scritte per esteso: giorno ISO o all'italiana, mese, anno.
func dayAbsolute(s string, loc *time.Location) (lo, hi time.Time, ok bool) {
	atoi := func(x string) int { n, _ := strconv.Atoi(x); return n }
	valid := func(y, mo, d int) bool {
		t := time.Date(y, time.Month(mo), d, 0, 0, 0, 0, loc)
		return mo >= 1 && mo <= 12 && t.Day() == d && t.Month() == time.Month(mo)
	}
	if m := isoDayRe.FindStringSubmatch(s); m != nil && valid(atoi(m[1]), atoi(m[2]), atoi(m[3])) {
		lo, hi = oneDay(time.Date(atoi(m[1]), time.Month(atoi(m[2])), atoi(m[3]), 0, 0, 0, 0, loc))
		return lo, hi, true
	}
	if m := itDayRe.FindStringSubmatch(s); m != nil && valid(atoi(m[3]), atoi(m[2]), atoi(m[1])) {
		lo, hi = oneDay(time.Date(atoi(m[3]), time.Month(atoi(m[2])), atoi(m[1]), 0, 0, 0, 0, loc))
		return lo, hi, true
	}
	if m := isoMonthRe.FindStringSubmatch(s); m != nil && atoi(m[2]) >= 1 && atoi(m[2]) <= 12 {
		lo = time.Date(atoi(m[1]), time.Month(atoi(m[2])), 1, 0, 0, 0, 0, loc)
		return lo, lo.AddDate(0, 1, 0), true
	}
	if m := yearRe.FindStringSubmatch(s); m != nil {
		lo = time.Date(atoi(m[1]), 1, 1, 0, 0, 0, 0, loc)
		return lo, lo.AddDate(1, 0, 0), true
	}
	return lo, hi, false
}

// dateSpan traduce un valore di data nell'intervallo da cercare:
//   - "oggi", "2026-11-24": quel giorno; "settimana", "mese", "2026-11": il periodo;
//   - "-7g": dal giorno di 7 giorni fa a oggi; "+30g": da oggi ai prossimi 30 giorni;
//   - ">x" dopo il periodo, ">=x" dal suo inizio, "<x" prima, "<=x" fino alla sua fine;
//   - "a..b" dall'inizio di a alla fine di b (estremi inclusi, anche aperti).
func dateSpan(v QValue, now time.Time) (span, bool) {
	t := func(x time.Time) *time.Time { return &x }
	if v.Op == "range" {
		var s span
		if v.A != "" {
			lo, _, _, ok := dayOf(v.A, now)
			if !ok {
				return s, false
			}
			s.lo = t(lo)
		}
		if v.B != "" {
			_, hi, _, ok := dayOf(v.B, now)
			if !ok {
				return s, false
			}
			s.hi = t(hi)
		}
		return s, true
	}
	lo, hi, off, ok := dayOf(v.A, now)
	if !ok {
		return span{}, false
	}
	switch v.Op {
	case "gt":
		return span{lo: t(hi)}, true
	case "ge":
		return span{lo: t(lo)}, true
	case "lt":
		return span{hi: t(lo)}, true
	case "le":
		return span{hi: t(hi)}, true
	}
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	switch off {
	case -1:
		return span{lo: t(lo), hi: t(today.AddDate(0, 0, 1))}, true
	case 1:
		return span{lo: t(today), hi: t(hi)}, true
	}
	return span{lo: t(lo), hi: t(hi)}, true
}
