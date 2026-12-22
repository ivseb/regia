package engine_test

import (
	"fmt"

	"regia/internal/engine"
)

// Una condizione si scrive nel linguaggio «campo: valore» e si valuta in memoria sui fatti di un elemento:
// le clausole separate da spazi valgono tutte, «oppure» separa le alternative, e un fatto
// assente rende falso il confronto.
func ExampleParseCondition() {
	facts := engine.Facts{}
	facts.Set("estimate_max", 120000.0)
	facts.Set("driver", "normativo")

	for _, src := range []string{
		"estimate_max: >50000 driver: normativo",
		"driver: strategico oppure estimate_max: <100000",
		"-driver: strategico",
		"regulatory_deadline: <2027-01-01",
	} {
		cond, err := engine.ParseCondition(src)
		fmt.Println(cond.Eval(facts), err)
	}
	_, err := engine.ParseCondition("estimate_max")
	fmt.Println(err != nil)
	// Output:
	// true <nil>
	// false <nil>
	// true <nil>
	// false <nil>
	// true
}
