package emergency

import (
	"encoding/json"
	"testing"
)

func TestResponseJSONContract(t *testing.T) {
	cases := map[string]struct {
		in   any
		want string
	}{
		"list":     {accessList{Items: nil}, `{"items":null}`},
		"settings": {settings{Enabled: true, Hours: 4}, `{"enabled":true,"hours":4}`},
	}
	for name, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", name, got, err, c.want)
		}
	}
}
