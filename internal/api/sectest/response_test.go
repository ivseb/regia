package sectest

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/sectest"
)

// Le risposte con elenco mantengono le chiavi delle vecchie mappe.
func TestResponsesKeepKeys(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"elenco vuoto", itemsResponse[sectest.Brief]{Items: []sectest.Brief{}}, `{"items":[]}`},
		{"scadenze", dueResponse{Items: []sectest.DueItem{}, Within: 60}, `{"items":[],"within":60}`},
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
