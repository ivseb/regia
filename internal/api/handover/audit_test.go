package handover

import (
	"encoding/json"
	"testing"
)

func TestHandoverAuditJSON(t *testing.T) {
	b, _ := json.Marshal(handoverAudit{To: "a", ToName: "N", Moved: map[string]int{"team": 1}, Reason: "r"})
	if string(b) != `{"to":"a","to_name":"N","moved":{"team":1},"reason":"r"}` {
		t.Fatal(string(b))
	}
}
