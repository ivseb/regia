package discovery

import (
	"fmt"
)

// Valid conta i caratteri e non i byte, e rifiuta il testo vuoto.
func ExampleValid() {
	fmt.Println(Valid("   ", 10))
	fmt.Println(Valid("perché", 6))
	fmt.Println(Valid("perché", 5))
	// Output:
	// false
	// true
	// false
}

// Una proposta ammette al più 15 requisiti e un solo compito per titolo.
func ExampleProposal_Valid() {
	p := Proposal{Title: "Portale clienti", Body: "Accesso unico."}
	fmt.Println(p.Valid("candidate"))
	fmt.Println(p.Valid("sogno"))
	p.Tasks = []Task{{Title: "Analisi"}, {Title: " analisi "}}
	fmt.Println(p.Valid("candidate"))
	// Output:
	// true
	// false
	// false
}
