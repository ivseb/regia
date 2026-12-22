package processes

import (
	"encoding/json"
	"testing"

	"regia/internal/engine"
)

// Il JSON delle risposte deve restare quello delle vecchie mappe: stesse chiavi e liste nulle
// che restano nulle.
func TestResponseJSONContract(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"list", processListResponse{Items: []engine.ProcessInfo{}, Checks: []string{"a"}}, `{"items":[],"checks":["a"],"actions":null}`},
		{"import", importProcessResponse{}, `{"process":null,"problems":null}`},
		{"check", checkDefinitionResponse{Problems: []engine.Problem{}}, `{"problems":[],"moving":null}`},
		{"guides", guideListResponse{}, `{"items":null}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}
