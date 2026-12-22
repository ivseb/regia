package catalog_test

import (
	"fmt"

	"regia/internal/modules/grc/catalog"
)

// SplitRef legge un riferimento a un requisito nella forma «quadro:riferimento».
func ExampleSplitRef() {
	fw, ref, ok := catalog.SplitRef("dora:Art. 9")
	fmt.Println(fw, "|", ref, "|", ok)
	_, _, ok = catalog.SplitRef("senza-due-punti")
	fmt.Println(ok)
	// Output:
	// dora | Art. 9 | true
	// false
}
