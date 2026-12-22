package access

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/access"
)

// Le risposte degli elenchi hanno le stesse chiavi delle mappe che sostituiscono, con la lista nulla ancora «null».
func TestListBodiesKeepKeys(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"semplice vuoto", itemsOf([]access.Item{}), `{"items":[]}`},
		{"semplice nullo", itemsOf[access.Item](nil), `{"items":null}`},
		{"campagne", campaignsBody{Items: []access.Campaign{}, CanManage: true}, `{"items":[],"can_manage":true,"can_see_all":false}`},
		{"applicazioni", applicationsBody{Items: []access.AppSummary{}, CanImport: true}, `{"items":[],"can_import":true}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, b, c.want)
		}
	}
}
