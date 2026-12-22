package audit

import (
	"encoding/json"
	"testing"
)

// Il registro scrive un oggetto vuoto quando il payload arriva NULL: un valore senza contenuto non deve
// diventare il testo JSON null, che cambierebbe la riga e l'hash della catena.
func TestPayloadJSONKeepsNullAndRawValues(t *testing.T) {
	type named string
	type row struct {
		Key string `json:"key"`
	}
	var nilMap map[string]any
	var nilRow *row
	var nilList []string
	for name, v := range map[string]any{"nil": nil, "mappa": nilMap, "puntatore": nilRow, "lista": nilList, "byte": []byte(nil)} {
		b, err := payloadJSON(v)
		if err != nil || b != nil {
			t.Fatalf("%s: atteso NULL, avuto %q (%v)", name, b, err)
		}
	}
	cases := []struct {
		in   any
		want string
	}{
		{map[string]any{"b": 1, "a": "x"}, `{"a":"x","b":1}`},
		{row{Key: "k"}, `{"key":"k"}`},
		{&row{Key: "k"}, `{"key":"k"}`},
		{struct{}{}, `{}`},
		{json.RawMessage(`{"n":1}`), `{"n":1}`},
		{[]byte(`{"n":2}`), `{"n":2}`},
		{`{"n":3}`, `{"n":3}`},
		{named(`{"n":4}`), `{"n":4}`},
		{[]string{}, `[]`},
	}
	for _, c := range cases {
		b, err := payloadJSON(c.in)
		if err != nil || string(b) != c.want {
			t.Fatalf("%#v: atteso %s, avuto %s (%v)", c.in, c.want, b, err)
		}
	}
}
