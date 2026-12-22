package portfolio

import (
	"fmt"
)

// Il punteggio è pesato e va da 0 a 100. Un criterio «lower_better», come il rischio, pesa contro:
// il voto più alto della scala dà il contributo minimo.
func ExampleTotal() {
	scale := []Level{{Value: 1, Label: "basso"}, {Value: 3, Label: "medio"}, {Value: 5, Label: "alto"}}
	def := &Definition{Criteria: []Criterion{
		{Key: "value", Name: "Valore", Weight: 3, Direction: "higher_better", Scale: scale},
		{Key: "risk", Name: "Rischio", Weight: 1, Direction: "lower_better", Scale: scale},
	}}
	total, err := Total(def, map[string]Vote{"value": {Value: 5}, "risk": {Value: 3}})
	fmt.Println(total, err)
	// Output:
	// 87.5 <nil>
}
