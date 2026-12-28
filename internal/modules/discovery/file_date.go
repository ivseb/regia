package discovery

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

const monthWords = `gen(?:naio)?|jan(?:uary)?|feb(?:braio|ruary)?|mar(?:zo|ch)?|apr(?:ile|il)?|mag(?:gio)?|may|giu(?:gno)?|june?|lug(?:lio)?|july?|` +
	`ago(?:sto)?|aug(?:ust)?|sett(?:embre)?|sep(?:t(?:ember)?)?|ott(?:obre)?|oct(?:ober)?|nov(?:embre|ember)?|dic(?:embre)?|dec(?:ember)?`

var (
	yearFirst  = regexp.MustCompile(`(?:^|\D)(20\d\d)[-._ ]?(0[1-9]|1[0-2])[-._ ]?(0[1-9]|[12]\d|3[01])(?:\D|$)`)
	dayFirst   = regexp.MustCompile(`(?:^|\D)(\d{1,2})[-._ ](\d{1,2})[-._ ](20\d\d)(?:\D|$)`)
	dayMonth   = regexp.MustCompile(`(?:^|\D)(\d{1,2})°?[-._ ]*(` + monthWords + `)(?:[-._ ]+(20\d\d))?(?:[^\p{L}\d]|$)`)
	monthStart = map[string]time.Month{"gen": 1, "jan": 1, "feb": 2, "mar": 3, "apr": 4, "mag": 5, "may": 5, "giu": 6, "jun": 6, "lug": 7, "jul": 7,
		"ago": 8, "aug": 8, "set": 9, "sep": 9, "ott": 10, "oct": 10, "nov": 11, "dic": 12, "dec": 12}
)

// dateInName trova nel nome di un file il giorno di cui parla, come «call 3 novembre» o «verbale 2026-11-19». Senza anno
// vale l'ultima volta che quel giorno è passato. Un giorno futuro non dice quando il testo è nato, quindi non conta.
func dateInName(name string, now time.Time) *time.Time {
	name = strings.ToLower(name)
	var day time.Time
	ok := false
	if m := yearFirst.FindStringSubmatch(name); m != nil {
		day, ok = realDay(m[1], number(m[2]), m[3])
	} else if m := dayFirst.FindStringSubmatch(name); m != nil {
		day, ok = realDay(m[3], number(m[2]), m[1])
	} else if m := dayMonth.FindStringSubmatch(name); m != nil {
		year := m[3]
		if year == "" {
			year = strconv.Itoa(now.Year())
		}
		month := int(monthStart[m[2][:3]])
		if day, ok = realDay(year, month, m[1]); m[3] == "" && (!ok || day.After(now)) {
			day, ok = realDay(strconv.Itoa(now.Year()-1), month, m[1])
		}
	}
	if !ok || day.After(now.Add(24*time.Hour)) {
		return nil
	}
	return &day
}

// realDay è mezzogiorno del giorno indicato, così resta lo stesso giorno in ogni fuso vicino; false se nel calendario non c'è.
func realDay(year string, month int, day string) (time.Time, bool) {
	d := time.Date(number(year), time.Month(month), number(day), 12, 0, 0, 0, time.UTC)
	return d, int(d.Month()) == month && d.Day() == number(day)
}

func number(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}
