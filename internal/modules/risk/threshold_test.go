package risk

import (
	"testing"

	"regia/internal/modules/risk/risks"
)

func TestRiskThresholdBasis(t *testing.T) {
	high, low := &risks.Score{Over: true}, &risks.Score{}
	for _, v := range []struct {
		item  risks.RiskItem
		want  *risks.Score
		basis string
	}{
		{risks.RiskItem{Inherent: high}, high, "inerente"},
		{risks.RiskItem{Inherent: high, Residual: low}, low, "residuo"},
		{risks.RiskItem{Inherent: low, Residual: high}, high, "residuo"},
		{risks.RiskItem{}, nil, "da valutare"},
	} {
		if score, basis := v.item.CurrentScore(); score != v.want || basis != v.basis {
			t.Fatal(score, basis)
		}
	}
}
