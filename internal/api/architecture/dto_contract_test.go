package architecture

import (
	"encoding/json"
	"testing"
)

// Le risposte devono restare identiche a quelle delle vecchie mappe: stesse chiavi, null per gli elenchi assenti.
func TestResponseContract(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"elenco vuoto", itemsResponse[any]{Items: []any{}}, `{"items":[]}`},
		{"elenco assente", itemsResponse[string]{}, `{"items":null}`},
		{"pagina", pageResponse[string]{Items: []string{"a"}, More: true}, `{"items":["a"],"more":true}`},
		{"id", idResponse{ID: "x"}, `{"id":"x"}`},
		{"team creato", teamCreatedResponse{ID: "x", DeliverySpaceID: "y"}, `{"id":"x","delivery_space_id":"y"}`},
	}
	for _, c := range cases {
		raw, err := json.Marshal(c.got)
		if err != nil || string(raw) != c.want {
			t.Errorf("%s: ottenuto %s (%v), atteso %s", c.name, raw, err, c.want)
		}
	}
}

func TestInputContract(t *testing.T) {
	var c addComponentInput
	if err := json.Unmarshal([]byte(`{"application_id":"a","relation":"uses"}`), &c); err != nil || c.ApplicationID != "a" || c.Relation != "uses" {
		t.Errorf("componente: %+v %v", c, err)
	}
	var tech setTechnologiesInput
	if err := json.Unmarshal([]byte(`{"technology_ids":["t"]}`), &tech); err != nil || len(tech.IDs) != 1 {
		t.Errorf("tecnologie: %+v %v", tech, err)
	}
	var a archiveTeamInput
	if err := json.Unmarshal([]byte(`{"archived":true}`), &a); err != nil || !a.Archived {
		t.Errorf("archivia: %+v %v", a, err)
	}
	var l linkCapabilityInput
	if err := json.Unmarshal([]byte(`{"element_id":"e"}`), &l); err != nil || l.ElementID != "e" {
		t.Errorf("collegamento: %+v %v", l, err)
	}
}
