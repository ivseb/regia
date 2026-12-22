package risk

import (
	"fmt"

	"regia/internal/modules/risk/config"
)

// Il punteggio è probabilità per impatto; la fascia dà il livello e la soglia di attenzione dice
// se il rischio la supera.
func ExampleMatrix_Band() {
	appetite := 6
	m := &config.Matrix{
		Likelihood: []config.Level{{Value: 1, Name: "raro"}, {Value: 2, Name: "possibile"}, {Value: 3, Name: "probabile"}},
		Impact:     []config.Level{{Value: 1, Name: "lieve"}, {Value: 2, Name: "serio"}, {Value: 3, Name: "grave"}},
		Bands:      []config.Band{{Key: "low", Name: "Basso", Min: 1, Max: 3}, {Key: "high", Name: "Alto", Min: 4, Max: 9}},
		Appetite:   &appetite,
	}
	score := 2 * 3
	fmt.Println(m.MaxScore(), m.Band(score).Name, m.Over(score), m.Over(score+1))
	fmt.Println(m.Band(10) == nil)
	// Output:
	// 9 Alto false true
	// true
}
