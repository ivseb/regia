package requirements

import (
	"encoding/json"
	"testing"
)

// Le risposte erano mappe: le chiavi e i valori nulli devono restare quelli.
func TestResponsesJSON(t *testing.T) {
	cases := []struct {
		v    any
		want string
	}{
		{inboxResponse{Items: nil}, `{"items":null,"more":false}`},
		{applyBaselineResponse{Created: []string{}}, `{"created":[]}`},
		{previewBaselineResponse{}, `{"items":null}`},
		{validateCatalogResponse{}, `{"problems":null}`},
		{configResponse{}, `{"catalogs":null,"settings":null,"policy":null,"teams":null,"roles":null,"statuses":null,"can_edit":false,"checks":null}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil || string(got) != c.want {
			t.Errorf("%s, atteso %s (%v)", got, c.want, err)
		}
	}
}
