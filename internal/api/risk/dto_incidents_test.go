package risk

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"regia/internal/modules/risk"
)

// Le risposte tipizzate devono produrre gli stessi byte delle mappe che sostituiscono (le mappe
// scrivono le chiavi in ordine alfabetico).
func mustMarshal(t *testing.T, v any) string {
	t.Helper()
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

func TestDraftExportMatchesMap(t *testing.T) {
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	got := mustMarshal(t, draftExport{Format: "regia.notification-draft/v1", Incident: "INC-1", IncidentTitle: "t", Scheme: "dora", SchemeName: "DORA",
		Stage: "initial", StageName: "Iniziale", Version: 2, Source: "persona", CreatedBy: "Ada", CreatedAt: at, Submitted: false,
		Sources: nil, Fields: []risk.NoticeField{}, Content: "testo"})
	want := mustMarshal(t, map[string]any{
		"format": "regia.notification-draft/v1", "incident": "INC-1", "incident_title": "t",
		"scheme": "dora", "scheme_name": "DORA", "stage": "initial", "stage_name": "Iniziale",
		"version": 2, "source": "persona", "created_by": "Ada", "created_at": at,
		"submitted": false, "sources": []string(nil), "fields": []risk.NoticeField{}, "content": "testo",
	})
	if got != want {
		t.Fatalf("esportazione diversa:\n%s\n%s", got, want)
	}
}

func TestListResponsesMatchMaps(t *testing.T) {
	cases := []struct{ got, want any }{
		{itemsOf([]string(nil)), map[string]any{"items": []string(nil)}},
		{itemsOf([]string{"a"}), map[string]any{"items": []string{"a"}}},
		{incidentListResponse{Items: []risk.IncidentItem{}, More: true, Partial: true}, map[string]any{"items": []risk.IncidentItem{}, "more": true, "partial": true}},
		{schemePreviewResponse{}, map[string]any{"valid": false, "result": (*risk.SchemeResult)(nil)}},
	}
	for _, c := range cases {
		if a, b := mustMarshal(t, c.got), mustMarshal(t, c.want); a != b {
			t.Errorf("risposta diversa:\n%s\n%s", a, b)
		}
	}
}
