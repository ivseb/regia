package report

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/docplan"
	"regia/internal/modules/report"
)

// Le risposte del portale hanno la stessa forma delle mappe che sostituiscono: «items» è un elenco, vuoto se non c'è nulla.
func TestPortalDTOJSON(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"documenti_vuoti", portalDocList{Items: []docplan.AuthorDoc{}}, `{"items":[]}`},
		{"persone", portalPeopleList{Items: []report.NamedField{{Key: "1", Name: "Anna"}}}, `{"items":[{"key":"1","name":"Anna"}]}`},
		{"supporto", portalSupportResult{Key: "DEM-1"}, `{"key":"DEM-1"}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if string(got) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
