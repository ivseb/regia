// Package yearsplit divide un esercizio nei suoi periodi di budget.
package yearsplit

import (
	"fmt"
	"time"
)

var monthNames = []string{"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"}

// Span è un periodo dell'esercizio, dal primo all'ultimo giorno compresi.
type Span struct {
	Name       string
	Ordinal    int
	Start, End time.Time
}

// Split divide l'esercizio nei periodi della granularità (year, semester, quarter, month): l'ultimo termina con
// l'esercizio anche se è più corto.
func Split(name string, start, end time.Time, granularity string) []Span {
	step := map[string]int{"year": 0, "semester": 6, "quarter": 3, "month": 1}[granularity]
	if step == 0 {
		return []Span{{Name: name, Ordinal: 1, Start: start, End: end}}
	}
	var out []Span
	label := map[string]string{"semester": "S", "quarter": "Q"}[granularity]
	from := start
	for i := 1; !from.After(end); i++ {
		to := from.AddDate(0, step, 0).AddDate(0, 0, -1)
		if to.After(end) {
			to = end
		}
		n := fmt.Sprintf("%s%d %s", label, i, name)
		if granularity == "month" {
			n = fmt.Sprintf("%s %d", monthNames[from.Month()-1], from.Year())
		}
		out = append(out, Span{Name: n, Ordinal: i, Start: from, End: to})
		from = to.AddDate(0, 0, 1)
	}
	return out
}
