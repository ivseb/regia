package grc

import (
	"fmt"
)

// SplitRef legge un riferimento a un requisito nella forma «quadro:riferimento».
func ExampleSplitRef() {
	fw, ref, ok := SplitRef("dora:Art. 9")
	fmt.Println(fw, "|", ref, "|", ok)
	_, _, ok = SplitRef("senza-due-punti")
	fmt.Println(ok)
	// Output:
	// dora | Art. 9 | true
	// false
}
