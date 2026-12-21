package risk

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/risk"
)

// L'elenco delle entità mantiene chiavi e liste vuote della risposta a mappa di prima.
func TestEntityListJSON(t *testing.T) {
	got, err := json.Marshal(entityList{Items: []risk.Entity{}, EntityTypes: []string{"ente creditizio"}})
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(got, &m); err != nil {
		t.Fatal(err)
	}
	if len(m) != 3 || m["can_edit"] != false || len(m["items"].([]any)) != 0 || len(m["entity_types"].([]any)) != 1 {
		t.Fatalf("risposta: %s", got)
	}
}
