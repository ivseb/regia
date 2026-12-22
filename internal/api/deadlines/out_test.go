package deadlines

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/deadlines"
)

func TestClassesOutJSONContract(t *testing.T) {
	b, _ := json.Marshal(classesOut{Items: []deadlines.Class{}, Kinds: []kindOut{{Kind: "waiver", Label: "Deroghe"}}})
	if string(b) != `{"items":[],"kinds":[{"kind":"waiver","label":"Deroghe"}]}` {
		t.Fatal(string(b))
	}
}
