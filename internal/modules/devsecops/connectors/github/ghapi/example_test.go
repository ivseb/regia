package ghapi

import "fmt"

// L'indirizzo di GitHub.com diventa quello dell'API; per un GitHub Enterprise Server si aggiunge /api/v3.
func ExampleNormalizeBaseURL() {
	for _, raw := range []string{"https://github.com", "https://ghe.example.com/", "https://ghe.example.com/api/v3"} {
		u, err := NormalizeBaseURL(raw, Public)
		fmt.Println(u, err)
	}
	// Output:
	// https://api.github.com <nil>
	// https://ghe.example.com/api/v3 <nil>
	// https://ghe.example.com/api/v3 <nil>
}
