package notify

import (
	"encoding/json"
	"testing"
)

func sameJSON(t *testing.T, got any, want map[string]any) {
	t.Helper()
	g, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	w, _ := json.Marshal(want)
	if string(g) != string(w) {
		t.Fatalf("JSON diverso:\n got %s\\nwant %s", g, w)
	}
}

func TestPayloadContracts(t *testing.T) {
	name := "Anna"
	empty := ""
	sameJSON(t, timesheetSubmittedPayload{Event: "submitted", MemberID: "m", Member: "Anna", Week: "2026-W01", Weeks: []string{"2026-W01"}, Count: 1, RequestID: "r"},
		map[string]any{"event": "submitted", "member_id": "m", "member": "Anna", "week": "2026-W01", "weeks": []string{"2026-W01"}, "count": 1, "request_id": "r"})
	sameJSON(t, timesheetOutcomePayload{Event: "approved", MemberID: "m", Week: "w"},
		map[string]any{"event": "approved", "member_id": "m", "week": "w"})
	sameJSON(t, timesheetOutcomePayload{Event: "rejected", MemberID: "m", Week: "w", Comment: "no", Actor: &name},
		map[string]any{"event": "rejected", "member_id": "m", "week": "w", "comment": "no", "actor": "Anna"})
	sameJSON(t, delegationPayload{Event: "named_by", MemberID: "m", Member: "B", Scope: "all", From: "2026-01-01", To: "2026-01-02", Actor: &empty},
		map[string]any{"event": "named_by", "member_id": "m", "member": "B", "scope": "all", "from": "2026-01-01", "to": "2026-01-02", "actor": ""})
	sameJSON(t, delegationPayload{Event: "revoked", MemberID: "m", Member: "B", Scope: "approvals", From: "a", To: "b"},
		map[string]any{"event": "revoked", "member_id": "m", "member": "B", "scope": "approvals", "from": "a", "to": "b"})
	sameJSON(t, approvalActivePayload{RequestID: "r", Stage: "s"}, map[string]any{"request_id": "r", "stage": "s"})
}

func TestMeetingPayloadContract(t *testing.T) {
	moved := MeetingNotice{Event: "moved", MeetingID: "id", Body: "CdA", Title: "T", Date: "2026-01-02", Time: "10:00", Location: "", Link: "",
		BeforeDate: "2026-01-01", BeforeTime: "", Reason: "r", Item: "DEM-9 X"}
	sameJSON(t, meetingPayloadOf(moved), map[string]any{"event": "moved", "meeting_id": "id", "body": "CdA", "title": "T", "date": "2026-01-02",
		"time": "10:00", "location": "", "link": "", "before_date": "2026-01-01", "before_time": "", "reason": "r", "item": "DEM-9 X"})
	cancelled := MeetingNotice{Event: "cancelled", MeetingID: "id", Body: "CdA", Title: "T", Date: "d", Time: "t", BeforeDate: "x"}
	sameJSON(t, meetingPayloadOf(cancelled), map[string]any{"event": "cancelled", "meeting_id": "id", "body": "CdA", "title": "T", "date": "d",
		"time": "t", "location": "", "link": ""})
}
