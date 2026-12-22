package collab

import (
	"encoding/json"
	"testing"
)

// Storia, registro e notifiche mantengono le chiavi di prima.
func TestPayloadsJSONContract(t *testing.T) {
	for _, c := range []struct {
		v    any
		want string
	}{
		{attachmentActivity{AttachmentID: "a", Name: "n"}, `{"attachment_id":"a","name":"n"}`},
		{attachmentCreateAudit{ElementID: "e", SHA256: "h", Size: 3, Mime: "text/plain"}, `{"element_id":"e","sha256":"h","size":3,"mime":"text/plain"}`},
		{attachmentRemoveAudit{ElementID: "e", SHA256: "h"}, `{"element_id":"e","sha256":"h"}`},
		{commentActivity{CommentID: "c"}, `{"comment_id":"c"}`},
		{commentAudit{ElementID: "e", Mentions: 2}, `{"element_id":"e","mentions":2}`},
		{commentDeleteAudit{ElementID: "e"}, `{"element_id":"e"}`},
		{commentNotice{CommentID: "c", Excerpt: "x"}, `{"comment_id":"c","excerpt":"x"}`},
	} {
		b, err := json.Marshal(c.v)
		if err != nil || string(b) != c.want {
			t.Errorf("%s %v", b, err)
		}
	}
}

// Il contenuto salvato del commento e la lettura delle menzioni restano compatibili con le righe esistenti.
func TestCommentContent(t *testing.T) {
	raw, err := commentJSON([]Mention{{ID: "1", Name: "Sara"}})
	if err != nil || string(raw) != `{"format":"markdown","mentions":[{"id":"1","name":"Sara"}]}` {
		t.Fatalf("%s %v", raw, err)
	}
	if got := mentionsOf(raw); len(got) != 1 || got[0].Name != "Sara" {
		t.Fatal(got)
	}
	if got := mentionsOf([]byte(`{"rule":"x"}`)); got == nil || len(got) != 0 {
		t.Fatalf("senza menzioni deve essere [] e non null: %#v", got)
	}
}
