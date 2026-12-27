package yearsplit

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func day(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func TestSplit(t *testing.T) {
	cases := []struct {
		name       string
		start, end string
		granShort  string
		want       []string // nome|inizio|fine
	}{
		{"FY2026", "2026-01-01", "2026-12-31", "year", []string{"FY2026|2026-01-01|2026-12-31"}},
		{"FY2026", "2026-01-01", "2026-12-31", "", []string{"FY2026|2026-01-01|2026-12-31"}},
		{"FY2026", "2026-01-01", "2026-12-31", "semester", []string{
			"S1 FY2026|2026-01-01|2026-06-30", "S2 FY2026|2026-07-01|2026-12-31"}},
		{"FY2026", "2026-01-01", "2026-12-31", "quarter", []string{
			"Q1 FY2026|2026-01-01|2026-03-31", "Q2 FY2026|2026-04-01|2026-06-30",
			"Q3 FY2026|2026-07-01|2026-09-30", "Q4 FY2026|2026-10-01|2026-12-31"}},
		// Esercizio a cavallo d'anno: i periodi seguono l'inizio, non l'anno solare.
		{"FY27", "2026-07-01", "2027-06-30", "quarter", []string{
			"Q1 FY27|2026-07-01|2026-09-30", "Q2 FY27|2026-10-01|2026-12-31",
			"Q3 FY27|2027-01-01|2027-03-31", "Q4 FY27|2027-04-01|2027-06-30"}},
		// L'ultimo periodo termina con l'esercizio anche se è più corto.
		{"FY2026", "2026-01-01", "2026-11-30", "quarter", []string{
			"Q1 FY2026|2026-01-01|2026-03-31", "Q2 FY2026|2026-04-01|2026-06-30",
			"Q3 FY2026|2026-07-01|2026-09-30", "Q4 FY2026|2026-10-01|2026-11-30"}},
		{"FY2026", "2026-11-01", "2027-01-15", "month", []string{
			"nov 2026|2026-11-01|2026-11-30", "dic 2026|2026-12-01|2026-12-31", "gen 2027|2027-01-01|2027-01-15"}},
	}
	for _, c := range cases {
		got := Split(c.name, day(c.start), day(c.end), c.granShort)
		var lines []string
		for i, p := range got {
			if p.Ordinal != i+1 {
				t.Errorf("%s/%s: ordinale %d alla posizione %d", c.name, c.granShort, p.Ordinal, i)
			}
			lines = append(lines, fmt.Sprintf("%s|%s|%s", p.Name, p.Start.Format(time.DateOnly), p.End.Format(time.DateOnly)))
		}
		if strings.Join(lines, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s/%s:\n%s\natteso:\n%s", c.name, c.granShort, strings.Join(lines, "\n"), strings.Join(c.want, "\n"))
		}
	}
}

func TestSplitCoversWithoutGaps(t *testing.T) {
	start, end := day("2026-02-10"), day("2027-03-20")
	for _, granShort := range []string{"semester", "quarter", "month"} {
		ps := Split("FY", start, end, granShort)
		if !ps[0].Start.Equal(start) || !ps[len(ps)-1].End.Equal(end) {
			t.Errorf("%s: i periodi non coprono l'esercizio", granShort)
		}
		for i := 1; i < len(ps); i++ {
			if !ps[i].Start.Equal(ps[i-1].End.AddDate(0, 0, 1)) {
				t.Errorf("%s: buco o sovrapposizione tra %s e %s", granShort, ps[i-1].Name, ps[i].Name)
			}
		}
	}
}
