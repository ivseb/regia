package planning

import (
	"encoding/json"
	"testing"
)

// Storia e registro mantengono le chiavi di prima.
func TestPayloadsJSONContract(t *testing.T) {
	b, _ := json.Marshal(windowPayload{Start: "2026-01-05", End: "2026-01-09"})
	if string(b) != `{"start":"2026-01-05","end":"2026-01-09"}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(changesAudit{Changes: []Change{{ID: "i", Key: "K-1", Start: "a", End: "b", Cause: "moved"}}})
	if string(b) != `{"changes":[{"id":"i","key":"K-1","start":"a","end":"b","cause":"moved"}]}` {
		t.Fatal(string(b))
	}
}
