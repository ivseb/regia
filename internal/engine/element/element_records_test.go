package element

import (
	"encoding/json"
	"testing"

	"regia/internal/engine/config"
)

// Il contenuto del registro e degli avvisi resta quello che scriveva il codice con le mappe:
// stesse chiavi, null dove c'era nil, chiave assente solo dove mancava.
func TestElementRecordsJSONContract(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"calendario eliminato", config.CalendarAudit{}, `{"before":null,"after":null}`},
		{"calendario spostato", config.CalendarAudit{Reassigned: []config.CalendarMove{{CalendarID: "c", ID: "u", Kind: "org_unit"}}},
			`{"before":null,"after":null,"reassigned":[{"calendar_id":"c","id":"u","kind":"org_unit"}]}`},
		{"regola eliminata", OrgRuleAudit{Key: "k", ProcessID: "p", Before: &OrgRuleView{Recipients: []OrgRecipient{{Kind: "role", Key: "owner"}}}},
			`{"key":"k","process_id":"p","before":{"event":"","stage":"","when":"","recipients":[{"kind":"role","key":"owner"}],"email":false,"message":"","enabled":false},"after":null}`},
		{"avviso", OrgNoticePayload{Event: "created", Process: "Richieste", RuleID: "r"},
			`{"event":"created","stage":"","process":"Richieste","rule_id":"r","message":""}`},
		{"blocco di eliminazione", DeletionBlocker{Code: "children", Count: 2}, `{"code":"children","count":2}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}

func TestDecodeRecipientsEmptyIsList(t *testing.T) {
	for _, raw := range [][]byte{nil, []byte("null"), []byte("[]")} {
		got, err := DecodeRecipients(raw)
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("%q: %v %v", raw, got, err)
		}
	}
}

func TestJSONBytesKeepsRawAndNil(t *testing.T) {
	if config.JsonBytes(nil) != nil {
		t.Error("nil deve restare NULL")
	}
	if got := config.JsonBytes(json.RawMessage(`{"a":1}`)); string(got) != `{"a":1}` {
		t.Errorf("raw: %s", got)
	}
	if got := config.JsonBytes(map[string]any{"target": "x"}); string(got) != `{"target":"x"}` {
		t.Errorf("mappa: %s", got)
	}
}
