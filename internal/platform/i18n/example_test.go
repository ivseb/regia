package i18n_test

import (
	"fmt"

	"regia/internal/platform/i18n"
)

// Norm riduce qualunque lingua del browser a una supportata; ciò che non si riconosce diventa l'italiano.
func ExampleNorm() {
	fmt.Println(i18n.Norm("en-GB"))
	fmt.Println(i18n.Norm(" EN "))
	fmt.Println(i18n.Norm("de"))
	// Output:
	// en
	// en
	// it
}
