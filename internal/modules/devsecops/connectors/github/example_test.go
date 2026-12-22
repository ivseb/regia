package github

import "fmt"

// Il motore si riconosce dall'autore o dal nome del ramo; tutto il resto è Renovate.
func ExampleUpdateEngine() {
	fmt.Println(UpdateEngine("dependabot[bot]", "main"))
	fmt.Println(UpdateEngine("renovate[bot]", "renovate/lodash-4.x"))
	// Output:
	// dependabot
	// renovate
}

// Il tipo di salto è il primo componente della versione che cambia.
func ExampleVersionKind() {
	fmt.Println(VersionKind("1.2.3", "2.0.0"))
	fmt.Println(VersionKind("1.2.3", "1.3.0"))
	fmt.Println(VersionKind("1.2.3", "1.2.4"))
	// Output:
	// major
	// minor
	// patch
}

// Un ramo vuoto vale (ramo predefinito); i nomi che git non ammette no.
func ExampleValidSourceBranch() {
	fmt.Println(ValidSourceBranch(""), ValidSourceBranch("release/1.4"), ValidSourceBranch("a..b"), ValidSourceBranch("refs/heads/x"))
	// Output:
	// true true false false
}
