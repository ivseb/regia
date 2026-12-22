package coverage_test

import (
	"testing"
	"time"

	"regia/internal/modules/grc/coverage"
)

// La copertura pesata conta di più un perimetro critico: coprire l'applicazione critica
// alza la percentuale pesata più che coprire quella a bassa criticità, a parità di coppie.
func TestWeightedCoverage(t *testing.T) {
	now := time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)
	build := func(coveredScope string) coverage.Counts {
		m := &coverage.Model{Now: now, Notice: now.AddDate(0, 0, 30), Weights: map[string]int{
			"application:crit": coverage.CriticalityWeight["critical"], "application:low": coverage.CriticalityWeight["low"]}}
		ev := &coverage.EvModel{ID: "e1", Status: "valid", ValidFrom: now.Add(-time.Hour), Scope: coveredScope}
		ctrl := &coverage.CtrlModel{ID: "c1", PhaseCat: "in_progress", Effectiveness: "effective", Evidence: []*coverage.EvModel{ev}}
		r := &coverage.ReqModel{ID: "r1", Assessable: true, Rows: []coverage.ApplRow{
			{Scope: "application:crit", Status: "applicable"},
			{Scope: "application:low", Status: "applicable"},
		}, Maps: []coverage.CtrlMap{{C: ctrl, Coverage: "full"}}}
		var c coverage.Counts
		for _, p := range m.Pairs(r) {
			c.Add(p)
		}
		c.Finish()
		return c
	}
	onCrit, onLow := build("application:crit"), build("application:low")
	if onCrit.Applicable != 3 || onCrit.Covered != 1 || onLow.Covered != 1 {
		t.Fatalf("coppie: %+v %+v", onCrit, onLow)
	}
	// Tre coppie: il tenant (peso 2), l'applicazione critica (4) e quella bassa (1).
	if onCrit.Percent != 33 || onLow.Percent != 33 {
		t.Fatalf("copertura semplice uguale: %d %d", onCrit.Percent, onLow.Percent)
	}
	if onCrit.WeightedPercent != 4*100/7 || onLow.WeightedPercent != 1*100/7 {
		t.Fatalf("copertura pesata: critica %d, bassa %d", onCrit.WeightedPercent, onLow.WeightedPercent)
	}
}
