package importer

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/importer"
)

// Una lista vuota resta «[]» nella risposta delle liste, come nella vecchia mappa.
func TestItemsResponseJSON(t *testing.T) {
	raw, err := json.Marshal(itemsResponse[importer.Run]{Items: []importer.Run{}})
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"items":[]}` {
		t.Errorf("lista vuota: %s", raw)
	}
	raw, _ = json.Marshal(itemsResponse[importer.Profile]{})
	if string(raw) != `{"items":null}` {
		t.Errorf("lista nulla: %s", raw)
	}
}

func TestStartInputDecoding(t *testing.T) {
	var in startInput
	if err := json.Unmarshal([]byte(`{"token":"t","email":"a@b.c"}`), &in); err != nil || in.Token != "t" || in.Email != "a@b.c" {
		t.Errorf("decodifica: %+v %v", in, err)
	}
}
