package continuity

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/continuity"
)

// Le risposte con elenco mantengono la chiave «items» delle vecchie mappe.
func TestItemsResponseKeepsKey(t *testing.T) {
	b, err := json.Marshal(itemsResponse[continuity.PlanRef]{Items: []continuity.PlanRef{}})
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != `{"items":[]}` {
		t.Errorf("%s", b)
	}
}
