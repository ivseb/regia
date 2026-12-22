package testmgmt

import (
	"fmt"
)

// La chiave di un risultato è «classe.nome»; un errore vale come fallimento e un test saltato
// come «na» (non applicabile).
func ExampleParseJUnit() {
	xml := `<testsuites><testsuite name="login">
	  <testcase classname="auth.Login" name="ok" time="1.2"/>
	  <testcase classname="auth.Login" name="bad"><failure message="500"/></testcase>
	  <testcase name="later"><skipped/></testcase>
	</testsuite></testsuites>`
	res, err := ParseJUnit([]byte(xml))
	fmt.Println(err)
	for _, r := range res {
		fmt.Println(r.Key, r.Status)
	}
	// Output:
	// <nil>
	// auth.Login.ok passed
	// auth.Login.bad failed
	// login.later na
}
