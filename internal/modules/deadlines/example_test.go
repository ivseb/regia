package deadlines

import (
	"fmt"
)

// CanRenew vale dentro il preavviso e fino a RenewGrace giorni dopo la scadenza, finché restano rinnovi.
func ExampleCanRenew() {
	max := 2
	fmt.Println(CanRenew(30, 60, 0, &max))
	fmt.Println(CanRenew(90, 60, 0, &max))
	fmt.Println(CanRenew(30, 60, 2, &max))
	fmt.Println(CanRenew(30, 60, 5, nil))
	// Output:
	// true
	// false
	// false
	// true
}
