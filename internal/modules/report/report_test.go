package report

import (
	"testing"

	"regia/internal/modules/report/core"
)

// Il servizio nasce con le misure di serie e gli altri moduli ne registrano di proprie.
func TestRecordableMeasures(t *testing.T) {
	s := New(nil)
	if _, ok := s.MeasureByName("test_sicurezza_scaduti"); ok {
		t.Fatal("la misura dei test di sicurezza non deve esserci prima che un altro modulo la registri")
	}
	s.RegisterMeasure(core.Measure{Name: "test_sicurezza_scaduti"})
	if _, ok := s.MeasureByName("test_sicurezza_scaduti"); !ok {
		t.Fatal("RegisterMeasure non ha registrato la misura")
	}
	if m, _ := s.MeasureByName("elements"); len(m.Missing(map[string]any{})) != 1 || len(m.Missing(map[string]any{"query": "tipo: bug"})) != 0 {
		t.Fatal("la misura elementi chiede la ricerca")
	}
	if m, _ := s.MeasureByName("applications"); len(m.Missing(map[string]any{"with_review": true})) != 1 || len(m.Missing(map[string]any{"with_review": true, "review_type": "x"})) != 0 {
		t.Fatal("la misura applications chiede il tipo di valutazione solo con «with_review»")
	}
}
