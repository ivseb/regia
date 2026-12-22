package governance

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/governance"
)

func TestListContracts(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"elenco vuoto", itemsOut[governance.Summary]{Items: []governance.Summary{}}, `{"items":[]}`},
		{"elenco assente", itemsOut[governance.Summary]{}, `{"items":null}`},
		{"organi", bodiesOut{Items: []governance.Body{}, Kinds: map[string]string{"cab": "CAB"}}, `{"items":[],"kinds":{"cab":"CAB"},"groups":null}`},
		{"verbale", minutesAudit{Page: "KB-1", Decisions: 2}, `{"page":"KB-1","decisions":2}`},
	}
	for _, c := range cases {
		raw, err := json.Marshal(c.got)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if string(raw) != c.want {
			t.Errorf("%s:\n  ottenuto %s\n  atteso   %s", c.name, raw, c.want)
		}
	}
}
