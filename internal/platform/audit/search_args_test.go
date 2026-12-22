package audit

import (
	"encoding/json"
	"testing"
	"time"

	"regia/internal/platform/audit/internal/auditsql"
)

func TestPayloadJSON(t *testing.T) {
	for in, want := range map[string]any{
		`{"a":1}`:     json.RawMessage(`{"a":1}`),
		`{"b":"<x>"}`: []byte(`{"b":"<x>"}`),
		`{"c":2}`:     `{"c":2}`,
		`{"d":9007199254740993}`: struct {
			D int64 `json:"d"`
		}{9007199254740993},
	} {
		got, err := payloadJSON(want)
		if err != nil || string(got) != in {
			t.Errorf("%T: %s %v", want, got, err)
		}
	}
	got, err := payloadJSON(map[string]any{"x": "<&>"})
	if err != nil || string(got) != `{"x":"\u003c\u0026\u003e"}` {
		t.Errorf("%s %v", got, err)
	}
}

func TestEntriesPayload(t *testing.T) {
	seq := int64(7)
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	list, err := entries([]auditsql.SearchEventsRow{
		{Seq: &seq, At: &at},
		{Seq: &seq, At: &at, Payload: []byte(`null`)},
		{Seq: &seq, At: &at, Payload: []byte(`{"n":1}`)},
	})
	if err != nil || len(list) != 3 {
		t.Fatal(err, list)
	}
	if list[0].Payload != nil || list[1].Payload != nil || list[2].Payload["n"] != float64(1) {
		t.Fatalf("%v", list)
	}
	if empty, _ := entries(nil); empty == nil {
		t.Fatal("la lista vuota deve restare []")
	}
}

func TestFilterArgs(t *testing.T) {
	if s, err := anyString(nil); s != nil || err != nil {
		t.Fatal(s, err)
	}
	if _, err := anyString(3); err == nil {
		t.Fatal("un tipo inatteso va rifiutato")
	}
	if ts, err := anyTime(time.Time{}); err != nil || !ts.Valid {
		t.Fatal(ts, err)
	}
}
