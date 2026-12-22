package testmgmt

import (
	"encoding/json"
	"testing"
)

// La risposta degli elenchi e quella delle creazioni mantengono le chiavi che l'interfaccia legge.
func TestDTOContracts(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"elenco pieno", itemsDTO[string]{Items: []string{"a"}}, `{"items":["a"]}`},
		{"elenco vuoto", itemsDTO[string]{Items: []string{}}, `{"items":[]}`},
		{"elenco assente", itemsDTO[string]{}, `{"items":null}`},
		{"id", idDTO{ID: "x"}, `{"id":"x"}`},
		{"firma collaudo senza decisioni", acceptanceSignDTO{Kind: "test_acceptance"}, `{"kind":"test_acceptance","review":null,"decided":null,"asked":null}`},
		{"firma pagina senza decisioni", pageSignDTO{Kind: "page"}, `{"kind":"page","page":null,"decided":null,"asked":null}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}
