package docplan

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/docplan"
)

// Le risposte mantengono le chiavi delle vecchie mappe.
func TestResponsesKeepKeys(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"elenco", itemsResponse[docplan.Version]{Items: []docplan.Version{}}, `{"items":[]}`},
		{"sollecito", remindResponse{Already: true, Sent: 2}, `{"view":null,"already":true,"sent":2}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, b, c.want)
		}
	}
}
