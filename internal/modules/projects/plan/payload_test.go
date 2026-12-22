package plan

import (
	"encoding/json"
	"reflect"
	"testing"

	"regia/internal/modules/planning"
)

// contractJSON confronta il JSON di un valore con quello atteso, chiave per chiave: distingue
// una chiave assente da `null` e da `[]`.
func contractJSON(t *testing.T, name string, got any, want string) {
	t.Helper()
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("%s: serializzazione: %v", name, err)
	}
	var a, b any
	if err := json.Unmarshal(raw, &a); err != nil {
		t.Fatalf("%s: JSON non valido: %v", name, err)
	}
	if err := json.Unmarshal([]byte(want), &b); err != nil {
		t.Fatalf("%s: atteso non valido: %v", name, err)
	}
	if !reflect.DeepEqual(a, b) {
		t.Errorf("%s:\n  ottenuto %s\n  atteso   %s", name, raw, want)
	}
}

func TestPlanUpdatedPayload(t *testing.T) {
	contractJSON(t, "full", planUpdated{Changes: []planning.Change{{ID: "i1", Key: "WP-1", Start: "2026-01-05", End: "2026-01-09", Cause: "moved"}}},
		`{"changes":[{"id":"i1","key":"WP-1","start":"2026-01-05","end":"2026-01-09","cause":"moved"}]}`)
	contractJSON(t, "empty list", planUpdated{Changes: []planning.Change{}}, `{"changes":[]}`)
	// Come la mappa con «changes» nullo: l'assenza di modifiche non diventa una lista vuota.
	contractJSON(t, "nil list", planUpdated{}, `{"changes":null}`)
}
