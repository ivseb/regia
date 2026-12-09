package report

import (
	"testing"
	"time"
)

func TestIndicatorStatus(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	cases := []struct {
		name              string
		v                 *float64
		dir               string
		target, warn, alt *float64
		want              string
	}{
		{"senza valore non è mai verde", nil, "lower_better", f(10), f(10), f(20), "nodata"},
		{"meno è meglio, dentro l'obiettivo", f(8), "lower_better", f(10), f(10), f(20), "ok"},
		{"meno è meglio, sul limite resta verde", f(10), "lower_better", f(10), f(10), f(20), "ok"},
		{"meno è meglio, oltre l'attenzione", f(12), "lower_better", f(10), f(10), f(20), "warn"},
		{"meno è meglio, oltre l'allarme", f(25), "lower_better", f(10), f(10), f(20), "alert"},
		{"senza soglia di attenzione vale l'obiettivo", f(12), "lower_better", f(10), nil, nil, "warn"},
		{"senza soglie né obiettivo è solo andamento", f(99), "lower_better", nil, nil, nil, "ok"},
		{"più è meglio, pieno", f(100), "higher_better", f(100), f(100), f(80), "ok"},
		{"più è meglio, sotto l'obiettivo", f(90), "higher_better", f(100), f(100), f(80), "warn"},
		{"più è meglio, sotto l'allarme", f(50), "higher_better", f(100), f(100), f(80), "alert"},
		{"zero con soglia zero: ogni critica è un allarme", f(1), "lower_better", f(0), f(0), f(0), "alert"},
		{"zero con soglia zero: nessuna critica", f(0), "lower_better", f(0), f(0), f(0), "ok"},
	}
	for _, c := range cases {
		if got := IndicatorStatus(c.v, c.dir, c.target, c.warn, c.alt); got != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}

func TestPeriodi(t *testing.T) {
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, time.UTC) }
	today := d(2026, time.November, 14)
	if p := periodOf("quarter", today); !p.Start.Equal(d(2026, 10, 1)) || !p.End.Equal(d(2027, 1, 1)) || !p.Last().Equal(d(2026, 12, 31)) {
		t.Errorf("trimestre: %+v", p)
	}
	if p := periodOf("month", today); !p.Start.Equal(d(2026, 11, 1)) || !p.Last().Equal(d(2026, 11, 30)) {
		t.Errorf("mese: %+v", p)
	}
	if p, ok := previousPeriod("quarter", today); !ok || !p.Start.Equal(d(2026, 7, 1)) || !p.Last().Equal(d(2026, 9, 30)) {
		t.Errorf("trimestre precedente: %+v %v", p, ok)
	}
	if p, ok := previousPeriod("year", d(2026, 1, 2)); !ok || !p.Start.Equal(d(2025, 1, 1)) {
		t.Errorf("anno precedente: %+v", p)
	}
	if _, ok := previousPeriod("rolling_30", today); ok {
		t.Error("un periodo mobile non si chiude")
	}
	if p := periodOf("rolling_30", today); !p.Start.Equal(d(2026, 10, 16)) || !p.Last().Equal(today) {
		t.Errorf("ultimi 30 giorni: %+v", p)
	}
	if p := periodOf("now", today); p.Bounded() || !p.storedEnd().Equal(today) {
		t.Errorf("adesso: %+v", p)
	}
}

func TestMisureRegistrabili(t *testing.T) {
	s := New(nil)
	if _, ok := s.MeasureByName("test_sicurezza_scaduti"); ok {
		t.Fatal("la misura dei test di sicurezza non deve esserci prima che un altro modulo la registri")
	}
	s.RegisterMeasure(Measure{Name: "test_sicurezza_scaduti"})
	if _, ok := s.MeasureByName("test_sicurezza_scaduti"); !ok {
		t.Fatal("RegisterMeasure non ha registrato la misura")
	}
	if m, _ := s.MeasureByName("elementi"); len(m.Missing(map[string]any{})) != 1 || len(m.Missing(map[string]any{"query": "tipo: bug"})) != 0 {
		t.Fatal("la misura elementi chiede la ricerca")
	}
	if m, _ := s.MeasureByName("applicazioni"); len(m.Missing(map[string]any{"con_valutazione": true})) != 1 || len(m.Missing(map[string]any{"con_valutazione": true, "review_type": "x"})) != 0 {
		t.Fatal("la misura applicazioni chiede il tipo di valutazione solo con «con_valutazione»")
	}
}
