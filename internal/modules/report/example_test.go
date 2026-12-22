package report

import (
	"fmt"
)

// Senza soglia di attenzione vale l'obiettivo; senza soglia di allarme non c'è allarme. Per un
// indicatore «higher_better» peggiora scendendo, per gli altri salendo.
func ExampleIndicatorStatus() {
	target, alert := 90.0, 70.0
	for _, v := range []float64{95, 85, 60} {
		fmt.Println(v, IndicatorStatus(&v, "higher_better", &target, nil, &alert))
	}
	fmt.Println("senza valore:", IndicatorStatus(nil, "higher_better", &target, nil, &alert))
	// Output:
	// 95 ok
	// 85 warn
	// 60 alert
	// senza valore: nodata
}
