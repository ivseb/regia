package contract

import "fmt"

// Le chiavi si riconoscono nei testi dati, una volta sola e nell'ordine in cui compaiono.
func ExampleCommitKeys() {
	for _, ref := range CommitKeys("HL-12 correggi il login", "feature/HL-12_fix", "ABC-7") {
		fmt.Println(ref)
	}
	// Output:
	// HL-12
	// ABC-7
}

// Pipeline e documentazione non hanno versioni da seguire.
func ExampleRepositoryRole_Versions() {
	fmt.Println(ApplicationCode.Versions(), SharedLibrary.Versions(), Pipeline.Versions(), Documentation.Versions())
	// Output:
	// true true false false
}
