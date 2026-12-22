package todo

import (
	"encoding/json"
	"testing"
)

// Le liste mantengono la chiave «items»; la notifica del budget le chiavi di sempre.
func TestOutJSONContract(t *testing.T) {
	b, _ := json.Marshal(itemsOut[string]{Items: []string{}})
	if string(b) != `{"items":[]}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(budgetAskNotice{Event: "e", Title: "t"})
	if string(b) != `{"event":"e","title":"t"}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(readyActionAudit{Input: map[string]any{"a": 1}, Result: map[string]any{}, ProposalID: ""})
	if string(b) != `{"input":{"a":1},"result":{},"needs_approval":false,"proposal_id":""}` {
		t.Fatal(string(b))
	}
}
