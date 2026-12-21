package work

import (
	"encoding/json"
	"testing"
)

// Il JSON di storia e audit deve restare quello che scrivevano le mappe di prima: stesse chiavi, null per le liste mancanti.
func TestBoardRecordsJSONContract(t *testing.T) {
	var noSlice []string
	cases := []struct {
		name string
		got  any
		want any
	}{
		{"epic", epicRefDTO{Epic: "WEB-1"}, map[string]any{"epic": "WEB-1"}},
		{"key_title", keyTitleDTO{Key: "P-1", Title: "Titolo"}, map[string]any{"key": "P-1", "title": "Titolo"}},
		{"work_package", workPackageKeyDTO{WorkPackage: "P-2"}, map[string]any{"work_package": "P-2"}},
		{"accept_impact", assignmentAcceptDTO{TeamID: "t", EpicID: "e"}, map[string]any{"team_id": "t", "epic_id": "e"}},
		{"accept_wp", assignmentAcceptDTO{TeamID: "t", EpicID: "e", WorkPackage: true}, map[string]any{"team_id": "t", "epic_id": "e", "work_package": true}},
		{"carry_over", carryOverDTO{Items: 3, To: "backlog"}, map[string]any{"items": 3, "to": "backlog"}},
		{"member_ref", memberRefDTO{ID: "m", Name: "Ada"}, map[string]any{"id": "m", "name": "Ada"}},
		{"element_ref", elementRefDTO{ID: "e", Key: "K-1", Title: "T"}, map[string]any{"id": "e", "key": "K-1", "title": "T"}},
		{"date", dateDTO{Date: "2026-01-02"}, map[string]any{"date": "2026-01-02"}},
		{"due", dueAuditDTO{Key: "K-1", Due: ""}, map[string]any{"key": "K-1", "due": ""}},
		{"labels_nil", labelsAuditDTO{Key: "K-1", Add: []string{"a"}, Remove: noSlice}, map[string]any{"key": "K-1", "add": []string{"a"}, "remove": noSlice}},
		{"label_delete", labelDeleteAuditDTO{Name: "x", Uses: 0}, map[string]any{"name": "x", "uses": int64(0)}},
		{"move_space", moveSpaceAuditDTO{FromKey: "A-1", ToKey: "B-2", From: "A", To: "B", Moved: 2},
			map[string]any{"from_key": "A-1", "to_key": "B-2", "from": "A", "to": "B", "moved": 2}},
		{"change_type", changeTypeAuditDTO{Key: "K-1", From: "story", To: "task", PhaseFrom: "Da fare", PhaseTo: "Da fare"},
			map[string]any{"key": "K-1", "from": "story", "to": "task", "lost_fields": noSlice, "phase_from": "Da fare", "phase_to": "Da fare"}},
		{"bulk", bulkAuditDTO{Summary: "s", Text: "", Applied: 1}, map[string]any{"summary": "s", "text": "", "applied": 1, "blocked": 0, "unchanged": 0}},
		{"board_publish", boardPublishAuditDTO{Model: "", Columns: 4}, map[string]any{"model": "", "columns": 4}},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(c.name, err)
		}
		want, err := json.Marshal(c.want)
		if err != nil {
			t.Fatal(c.name, err)
		}
		if string(normalizedJSON(t, got)) != string(normalizedJSON(t, want)) {
			t.Errorf("%s: %s, atteso %s", c.name, got, want)
		}
	}
}

// normalizedJSON riscrive il JSON con le chiavi in ordine, così il confronto non dipende dall'ordine dei campi.
func normalizedJSON(t *testing.T, raw []byte) []byte {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return out
}
