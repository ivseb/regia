package views

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/views"
)

// L'involucro delle liste mantiene la chiave «items»; una lista vuota resta [].
func TestItemsOutJSONContract(t *testing.T) {
	b, _ := json.Marshal(itemsOut[views.Group]{Items: []views.Group{}})
	if string(b) != `{"items":[]}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(itemsOut[views.Group]{Items: []views.Group{{ID: "g", Name: "N"}}})
	if string(b) != `{"items":[{"id":"g","name":"N"}]}` {
		t.Fatal(string(b))
	}
}
