package collab

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/collab"
)

func TestListsJSONContract(t *testing.T) {
	b, _ := json.Marshal(commentsOut{Items: []collab.Comment{}})
	if string(b) != `{"items":[]}` {
		t.Fatal(string(b))
	}
	b, _ = json.Marshal(attachmentsOut{Items: []collab.Attachment{}, MaxBytes: 5})
	if string(b) != `{"items":[],"max_bytes":5}` {
		t.Fatal(string(b))
	}
}
