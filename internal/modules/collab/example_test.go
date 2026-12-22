package collab

import (
	"fmt"
)

// Excerpt toglie i segni del markdown, riduce un link al suo testo e taglia a n caratteri, «…» compresa.
func ExampleExcerpt() {
	fmt.Println(Excerpt("**Urgente**: leggi [la nota](https://example.test/n) prima di giovedì", 80))
	fmt.Println(Excerpt("una frase abbastanza lunga da essere tagliata", 20))
	// Output:
	// Urgente: leggi la nota prima di giovedì
	// una frase abbastanz…
}

// ServedType non serve mai come tali i formati attivi: un SVG scaricato resta un file generico.
func ExampleServedType() {
	fmt.Println(ServedType("image/svg+xml"))
	fmt.Println(ServedType("text/csv"))
	// Output:
	// application/octet-stream
	// text/csv; charset=utf-8
}
