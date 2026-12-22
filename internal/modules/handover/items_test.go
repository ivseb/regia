package handover

import (
	"encoding/json"
	"testing"
)

// Le voci omettono i campi del ruolo quando sono vuoti.
func TestItemJSONContract(t *testing.T) {
	b, _ := json.Marshal(itemOf(KindTeam, "i", "", "T", ""))
	if string(b) != `{"kind":"team","id":"i","key":"","title":"T"}` {
		t.Fatal(string(b))
	}
}
