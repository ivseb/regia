package risk

import "testing"

func TestRiskThresholdBasis(t *testing.T) {
	high, low := &Score{Over: true}, &Score{}
	for _, v := range []struct {
		item  RiskItem
		want  *Score
		basis string
	}{
		{RiskItem{Inherent: high}, high, "inerente"},
		{RiskItem{Inherent: high, Residual: low}, low, "residuo"},
		{RiskItem{Inherent: low, Residual: high}, high, "residuo"},
		{RiskItem{}, nil, "da valutare"},
	} {
		if score, basis := v.item.currentScore(); score != v.want || basis != v.basis {
			t.Fatal(score, basis)
		}
	}
}
