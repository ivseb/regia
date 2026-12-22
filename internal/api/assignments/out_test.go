package assignments

import (
	"encoding/json"
	"testing"

	"regia/internal/platform/separation"
)

// Le risposte mantengono le chiavi di prima; gli avvisi vuoti restano una lista, non null.
func TestOutJSONContract(t *testing.T) {
	b, _ := json.Marshal(assignedOut{ID: "x", Warnings: []separation.Warning{}})
	if string(b) != `{"id":"x","warnings":[]}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(memberAssignmentsOut{Items: nil})
	if string(b) != `{"items":null}` {
		t.Fatal(string(b))
	}
}
