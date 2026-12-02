package calendar

import (
	"testing"
	"time"
)

func mk(t *testing.T, c *Calendar) *Calendar {
	t.Helper()
	if err := c.Prepare(); err != nil {
		t.Fatal(err)
	}
	return c
}

// Il calendario predefinito dà gli stessi risultati delle funzioni del pacchetto, giorno per giorno.
func TestDefaultUgualeAlPacchetto(t *testing.T) {
	for dd := d("2026-01-01"); dd.Before(d("2028-12-31")); dd = dd.AddDate(0, 0, 1) {
		if Default.Workday(dd) != Workday(dd) || Default.Holiday(dd) != Holiday(dd) {
			t.Fatalf("%s: il predefinito si discosta dal pacchetto", dd.Format(time.DateOnly))
		}
	}
	if Default.Nominal() != 5 {
		t.Fatalf("giorni a settimana: %d", Default.Nominal())
	}
	var nilCal *Calendar
	if nilCal.Workday(d("2026-12-08")) || !nilCal.Workday(d("2026-12-09")) {
		t.Fatal("un calendario nil vale il predefinito")
	}
}

func TestChiusuraPatronoESabato(t *testing.T) {
	c := mk(t, &Calendar{Name: "Milano", Country: "IT", National: true, Week: []int{1, 2, 3, 4, 5, 6}, Days: []Special{
		{Kind: KindClosure, Name: "Ponte", From: "2026-12-28", To: "2026-12-31"},
		{Kind: KindPatron, Name: "Sant'Ambrogio", From: "2020-12-07", Yearly: true},
		{Kind: KindWorking, Name: "Recupero", From: "2026-12-13"}, // domenica lavorata
	}})
	// Il patrono vale ogni anno: lunedì 7 dicembre 2026 e martedì 7 dicembre 2027.
	for _, s := range []string{"2026-12-07", "2027-12-07", "2030-12-07", "2026-12-29", "2026-12-08"} {
		if c.Workday(d(s)) {
			t.Errorf("%s dovrebbe essere non lavorativo", s)
		}
	}
	// Il sabato è lavorativo, la domenica no, tranne quella di recupero.
	if !c.Workday(d("2026-12-05")) || c.Workday(d("2026-12-06")) || !c.Workday(d("2026-12-13")) {
		t.Error("sabato lavorativo, domenica no, domenica di recupero sì")
	}
	// Dal 7 al 12 dicembre: il 7 è il patrono, l'8 l'Immacolata; restano 9, 10, 11 e il sabato 12.
	if n := c.Workdays(d("2026-12-07"), d("2026-12-12")); n != 4 {
		t.Errorf("giorni lavorativi: %d", n)
	}
	// Da lunedì 21 dicembre + 5 giorni: 22, 23, 24 (25 e 26 festivi), 27 domenica, 28-31 chiusi,
	// 1 gennaio festivo, sabato 2 lavorativo (il quarto), il quinto è lunedì 4.
	if got := c.AddWorkdays(d("2026-12-21"), 5); !got.Equal(d("2027-01-04")) {
		t.Errorf("AddWorkdays: %s", got.Format(time.DateOnly))
	}
	if c.Nominal() != 6 {
		t.Errorf("giorni a settimana: %d", c.Nominal())
	}
}

func TestPeriodoCheScavallaLAnno(t *testing.T) {
	c := mk(t, &Calendar{Name: "Natale", Country: "", National: false, Week: []int{1, 2, 3, 4, 5}, Days: []Special{
		{Kind: KindClosure, Name: "Chiusura invernale", From: "2026-12-24", To: "2027-01-06", Yearly: true},
	}})
	for _, s := range []string{"2026-12-24", "2027-01-05", "2027-12-27", "2028-01-03"} {
		if c.Workday(d(s)) {
			t.Errorf("%s dovrebbe essere chiuso", s)
		}
	}
	// Senza festività nazionali il 1 maggio 2028 (lunedì) è lavorativo.
	if !c.Workday(d("2028-05-01")) {
		t.Error("senza festività nazionali il 1 maggio è un giorno normale")
	}
	if k, n := c.Why(d("2027-01-04")); k != KindClosure || n != "Chiusura invernale" {
		t.Errorf("Why: %s %s", k, n)
	}
}

func TestValidazione(t *testing.T) {
	bad := []*Calendar{
		{Name: "", Week: []int{1}},
		{Name: "x", Week: nil},
		{Name: "x", Week: []int{8}},
		{Name: "x", Country: "ITA", Week: []int{1}},
		{Name: "x", Week: []int{1}, Days: []Special{{Kind: "boh", Name: "a", From: "2026-01-01"}}},
		{Name: "x", Week: []int{1}, Days: []Special{{Kind: KindClosure, Name: "a", From: "2026-01-05", To: "2026-01-01"}}},
		{Name: "x", Week: []int{1}, Days: []Special{{Kind: KindClosure, Name: "", From: "2026-01-05"}}},
		{Name: "x", Week: []int{1}, Days: []Special{{Kind: KindClosure, Name: "a", From: "2026-13-05"}}},
	}
	for i, c := range bad {
		if err := c.Prepare(); err == nil {
			t.Errorf("caso %d: doveva fallire", i)
		}
	}
}
