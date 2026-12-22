package planning

import (
	"encoding/json"
	"testing"
)

// Senza modifiche la risposta resta «changes: null», come con la mappa di prima.
func TestOutJSONContract(t *testing.T) {
	for _, c := range []struct {
		v    any
		want string
	}{
		{changesOut{}, `{"changes":null}`},
		{roadmapOut{Items: nil}, `{"items":null}`},
		{loadOut{Items: nil}, `{"items":null}`},
	} {
		b, _ := json.Marshal(c.v)
		if string(b) != c.want {
			t.Errorf("%s", b)
		}
	}
}
