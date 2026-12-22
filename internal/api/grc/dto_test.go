package grc

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/grc"
)

// Le risposte tipizzate devono dare lo stesso JSON delle mappe che hanno sostituito.
func TestResponseJSON(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"elenco vuoto", listOf([]grc.MappingView{}), `{"items":[]}`},
		{"elenco nullo", listOf[grc.MappingView](nil), `{"items":null}`},
		{"corrispondenze", mappingList{Items: []grc.MappingView{}, Relations: map[string]string{"related": "correlato"}},
			`{"items":[],"relations":{"related":"correlato"}}`},
		{"ricetta eliminata", recipeDeleted{Campaigns: 2}, `{"campaigns":2}`},
		{"importazione", mappingImportResult{Created: 3, Rows: 5}, `{"created":3,"rows":5}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
