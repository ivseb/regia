package demand

import (
	"testing"
	"time"

	"regia/internal/engine"
)

func TestTrimestri(t *testing.T) {
	q, err := parseQuarter("2027-Q3")
	if err != nil || q.start().Format(time.DateOnly) != "2027-07-01" || q.end().Format(time.DateOnly) != "2027-09-30" {
		t.Fatalf("terzo trimestre 2027: %v %v → %v", err, q.start(), q.end())
	}
	if q4, _ := parseQuarter("2026-Q4"); q4.end().Format(time.DateOnly) != "2026-12-31" || !q4.before(q) {
		t.Fatalf("quarto trimestre 2026: %v", q4.end())
	}
	for _, bad := range []string{"", "2027", "2027-Q5", "2027-Q0", "2027-T1", "27-Q1", "2027-Q1x"} {
		if _, err := parseQuarter(bad); err == nil {
			t.Fatalf("%q non è un trimestre", bad)
		}
	}
	if got := quarterOf(time.Date(2027, 9, 30, 0, 0, 0, 0, time.UTC)).String(); got != "2027-Q3" {
		t.Fatalf("il 30 settembre sta nel terzo trimestre: %s", got)
	}
}

func TestPeriodoDellaRichiesta(t *testing.T) {
	s := func(v string) *string { return &v }
	// I due trimestri si danno insieme, in ordine; vuoti entrambi tolgono il periodo.
	for name, d := range map[string]Data{
		"solo l'inizio":     {PeriodFrom: s("2027-Q1")},
		"inizio senza fine": {PeriodFrom: s("2027-Q1"), PeriodTo: s("")},
		"fine prima":        {PeriodFrom: s("2027-Q3"), PeriodTo: s("2027-Q1")},
		"formato":           {PeriodFrom: s("2027-T1"), PeriodTo: s("2027-T2")},
	} {
		if d.validatePeriod() == nil {
			t.Fatalf("%s: doveva essere rifiutato", name)
		}
	}
	for name, d := range map[string]Data{
		"niente":  {},
		"toglie":  {PeriodFrom: s(""), PeriodTo: s("")},
		"un anno": {PeriodFrom: s("2027-Q1"), PeriodTo: s("2027-Q4")},
		"uguali":  {PeriodFrom: s("2027-Q2"), PeriodTo: s("2027-Q2")},
	} {
		if err := d.validatePeriod(); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// Cambia solo se i trimestri sono diversi da quelli della finestra di adesso.
	a, b := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 9, 30, 0, 0, 0, 0, time.UTC)
	el := &engine.Element{StartAt: &a, DueAt: &b}
	if (Data{PeriodFrom: s("2027-Q1"), PeriodTo: s("2027-Q3")}).periodChanges(el) {
		t.Fatal("lo stesso periodo non è una modifica")
	}
	if !(Data{PeriodFrom: s("2027-Q1"), PeriodTo: s("2027-Q4")}).periodChanges(el) || !(Data{PeriodFrom: s(""), PeriodTo: s("")}).periodChanges(el) {
		t.Fatal("un periodo diverso, o toglierlo, è una modifica")
	}
	if (Data{PeriodFrom: s(""), PeriodTo: s("")}).periodChanges(&engine.Element{}) {
		t.Fatal("togliere un periodo che non c'è non è una modifica")
	}
}
