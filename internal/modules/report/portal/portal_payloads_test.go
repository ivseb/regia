package portal

import (
	"encoding/json"
	"testing"
)

// Le chiavi e i valori nulli dei contenuti scritti dal portale sono quelli delle mappe che sostituiscono.
func TestPortalPayloadsJSON(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"referent_quote_vuoto", referentNotice{Event: "close_declined"}, `{"event":"close_declined","quote":""}`},
		{"referent_quote", referentNotice{Event: "clarify_asked", Quote: "perché?"}, `{"event":"clarify_asked","quote":"perché?"}`},
		{"evento_senza_messaggio", eventNotice{Event: "follow_nudge"}, `{"event":"follow_nudge"}`},
		{"evento_con_messaggio", eventNotice{Event: "follow_nudge", Quote: "ciao"}, `{"event":"follow_nudge","quote":"ciao"}`},
		{"destinatari_assenti", recipientsAudit{}, `{"to":null}`},
		{"destinatari", recipientsAudit{To: []string{"Anna"}}, `{"to":["Anna"]}`},
		{"sollecito", nudgeAudit{To: []string{"Anna"}, Note: true}, `{"to":["Anna"],"note":true}`},
		{"chiusura", closeAnswerAudit{Answer: "closed"}, `{"answer":"closed"}`},
		{"allegato_storia", attachmentAdded{AttachmentID: "a1", Name: "f.pdf"}, `{"attachment_id":"a1","name":"f.pdf"}`},
		{"allegato_registro", attachmentAudit{ElementID: "e1", SHA256: "ab", Size: 3, Mime: "text/plain", From: "portal_draft"},
			`{"element_id":"e1","sha256":"ab","size":3,"mime":"text/plain","from":"portal_draft"}`},
		{"regola", routingRule{Rule: "Sponsor dal portale", Action: "assign_role", Note: "member"}, `{"rule":"Sponsor dal portale","action":"assign_role","note":"member"}`},
		{"voce", entryAudit{Entry: "nuova"}, `{"entry":"nuova"}`},
		{"commento", commentBody{Format: "markdown", Mentions: []any{}}, `{"format":"markdown","mentions":[]}`},
		{"commento_storia", commentAdded{CommentID: "c1"}, `{"comment_id":"c1"}`},
		{"impostazioni", portalSettingsAudit{Types: 2}, `{"types":2}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if string(got) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
