package incidents

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// Il JSON dei tipi che hanno sostituito le mappe deve restare quello di prima: i valori attesi
// sono scritti con le mappe che questi tipi rimpiazzano.
func TestIncidentViewJSONContract(t *testing.T) {
	cases := []struct{ got, want any }{
		{IncidentOptions{Cause: Causes, DataLoss: DataLoss}, map[string]map[string]string{"data_loss": DataLoss, "cause": Causes}},
		{IncidentCan{Manage: true}, map[string]bool{"manage": true}},
	}
	for _, c := range cases {
		got, _ := json.Marshal(c.got)
		want, _ := json.Marshal(c.want)
		if string(got) != string(want) {
			t.Errorf("JSON diverso:\n%s\n%s", got, want)
		}
	}
}

func TestNoticePayloadJSON(t *testing.T) {
	cases := []struct {
		got  NoticePayload
		want map[string]any
	}{
		{NoticePayload{Hint: "h", Reference: "r"}, map[string]any{"hint": "h", "reference": "r"}},
		{NoticePayload{Hint: "", Reference: "", Voluntary: true}, map[string]any{"hint": "", "reference": "", "voluntary": true}},
	}
	for _, c := range cases {
		raw, _ := json.Marshal(c.got)
		wantRaw, _ := json.Marshal(c.want)
		if string(raw) != string(wantRaw) {
			t.Errorf("payload %s, atteso %s", raw, wantRaw)
		}
	}
}

func TestAuditPayloadShapes(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 30, 0, 0, time.UTC)
	ref, ch := "P-1", "pec"
	correct := CorrectAudit{NotificationAudit{"inc", "stage"}, "motivo",
		SubmissionSnapshot{&at, nil, &ch}, SubmissionSnapshot{nil, &ref, nil}}
	want := map[string]any{"incident": "inc", "stage": "stage", "reason": "motivo",
		"before": map[string]any{"submitted_at": &at, "reference": (*string)(nil), "channel": &ch},
		"after":  map[string]any{"submitted_at": (*time.Time)(nil), "reference": &ref, "channel": (*string)(nil)}}
	cases := []struct {
		name      string
		got, want any
	}{
		{"correct", correct, want},
		{"submit", submitAudit{NotificationAudit{"inc", "stage"}, true}, map[string]any{"incident": "inc", "stage": "stage", "late": true}},
		{"reopen", ReopenAudit{NotificationAudit{"inc", "stage"}, "m", ""}, map[string]any{"incident": "inc", "stage": "stage", "reason": "m", "was_not_required_note": ""}},
		{"draft", DraftVersionAudit{NotificationAudit{"inc", "stage"}, 3, "persona"}, map[string]any{"incident": "inc", "stage": "stage", "version": 3, "source": "persona"}},
		{"activity", DraftVersionActivity{NotificationStage{"s", "f"}, 2, "assistente"}, map[string]any{"scheme": "s", "stage": "f", "version": 2, "source": "assistente"}},
		{"classify", classifyAudit{true, 2}, map[string]any{"major": true, "notifications": 2}},
		{"due", DueNotice{"notification_due", "DORA", "Iniziale", "01/12/2026 10:30"}, map[string]any{"event": "notification_due", "scheme": "DORA", "stage": "Iniziale", "due": "01/12/2026 10:30"}},
	}
	for _, c := range cases {
		a, _ := json.Marshal(c.got)
		b, _ := json.Marshal(c.want)
		var x, y any
		_ = json.Unmarshal(a, &x)
		_ = json.Unmarshal(b, &y)
		if !reflect.DeepEqual(x, y) {
			t.Errorf("%s: %s, atteso %s", c.name, a, b)
		}
	}
}
