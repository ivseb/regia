package reviews

import (
	"encoding/json"
	"testing"
)

// Le risposte che prima erano mappe devono avere le stesse chiavi.
func TestResponsesKeepKeys(t *testing.T) {
	cases := map[string]struct {
		got  any
		keys []string
	}{
		"config":   {configOut{}, []string{"can_edit", "outcomes_default", "templates", "triggers", "types"}},
		"problems": {problemsOut{}, []string{"problems"}},
		"fields":   {dossierFieldsOut{}, []string{"fields"}},
		"history":  {historyOut{}, []string{"items"}},
	}
	for name, c := range cases {
		raw, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		got := make([]string, 0, len(m))
		for k := range m {
			got = append(got, k)
		}
		if len(got) != len(c.keys) {
			t.Errorf("%s: %v, attese %v", name, got, c.keys)
			continue
		}
		for _, k := range c.keys {
			if _, ok := m[k]; !ok {
				t.Errorf("%s: manca %q in %s", name, k, raw)
			}
		}
	}
}
