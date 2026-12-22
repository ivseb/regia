package privacy

import (
	"encoding/json"
	"reflect"
	"testing"
)

// Il contenuto del registro e degli avvisi deve restare quello che scrivevano le vecchie mappe.
func TestPayloadsKeepKeys(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want map[string]any
	}{
		{"avviso con scadenza", breachAlertPayload{Event: EventBreachPossible, Due: "01/02/2026 10:00"},
			map[string]any{"event": EventBreachPossible, "due": "01/02/2026 10:00"}},
		{"avviso da valutare", breachAlertPayload{Event: EventBreachToAssess}, map[string]any{"event": EventBreachToAssess}},
		{"segno di violazione", breachMarkAudit{Personal: true, Treatments: 2}, map[string]any{"personal": true, "treatments": float64(2)}},
		{"notifica negata", breachNotifyAudit{}, map[string]any{"not_required": false, "cleared": false}},
		{"salvataggio DPIA", dpiaSaveAudit{TreatmentID: "t", Risks: 1, Controls: 3},
			map[string]any{"treatment_id": "t", "risks": float64(1), "controls": float64(3)}},
		{"passaggio DPIA", dpiaTransitionAudit{From: "draft", To: "in_review"}, map[string]any{"from": "draft", "to": "in_review"}},
		{"trattamento", treatmentAudit{Name: "n"}, map[string]any{"name": "n"}},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(err)
		}
		var got map[string]any
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, atteso %v", c.name, got, c.want)
		}
	}
}

// Una DPIA senza collegamenti mostra liste vuote, non null, e i riferimenti mancanti restano null.
func TestDPIAEmptyListsAreArrays(t *testing.T) {
	d := &DPIA{Risks: []ElRef{}, Controls: []ElRef{}, Reviews: []ReviewRef{}}
	b, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"risks", "controls", "reviews"} {
		if l, ok := got[k].([]any); !ok || len(l) != 0 {
			t.Errorf("%s: %v, atteso []", k, got[k])
		}
	}
	for _, k := range []string{"review_id", "review", "submitted_at", "approved_at", "approved_by"} {
		if v, ok := got[k]; !ok || v != nil {
			t.Errorf("%s: %v, atteso null", k, v)
		}
	}
}
