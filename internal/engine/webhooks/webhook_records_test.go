package webhooks

import (
	"context"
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
		t.Fatalf("JSON diverso:\n got %s\nwant %s", g, w)
	}
}

// Il corpo dei webhook è firmato: le struct devono scrivere gli stessi byte delle mappe di prima.
func TestEventDataContracts(t *testing.T) {
	sameJSON(t, createdData{Phase: "Bozza"}, map[string]any{"phase": "Bozza"})
	sameJSON(t, createdData{}, map[string]any{"phase": nil})
	sameJSON(t, phaseChangedData{From: "A", To: "B"}, map[string]any{"from": "A", "to": "B", "comment": nil})
	sameJSON(t, approvalDecidedData{Decision: "approved", Conditions: []any{"x"}}, map[string]any{"decision": "approved", "comment": nil, "conditions": []any{"x"}})
	sameJSON(t, reviewCompletedData{Review: "r", ReviewType: "t", Team: nil, Outcome: "ok"}, map[string]any{"review": "r", "review_type": "t", "team": nil, "outcome": "ok"})
	empty := ""
	sameJSON(t, commentData{CommentID: "c", Text: &empty}, map[string]any{"comment_id": "c", "text": ""})
	sameJSON(t, commentData{CommentID: "c", Restricted: true}, map[string]any{"comment_id": "c", "restricted": true})
	sameJSON(t, commentData{CommentID: nil}, map[string]any{"comment_id": nil})
	sameJSON(t, pingData{WebhookID: "w", Message: "m"}, map[string]any{"webhook_id": "w", "message": "m"})
}

func TestAuditContracts(t *testing.T) {
	on := true
	sameJSON(t, createAudit{Active: true, Events: []string{"a"}, Filter: false}, map[string]any{"events": []string{"a"}, "active": true, "filter": false})
	sameJSON(t, updateAudit{Events: []string{"a"}, Filter: true}, map[string]any{"events": []string{"a"}, "active": (*bool)(nil), "filter": true})
	sameJSON(t, updateAudit{Active: &on, Events: []string{"a"}}, map[string]any{"events": []string{"a"}, "active": &on, "filter": false})
	sameJSON(t, redeliverAudit{Delivery: "d", NewDelivery: "n"}, map[string]any{"delivery": "d", "new_delivery": "n"})
}

// TestEventDataNullAdded: un evento senza forma propria con «added» nullo dà dati vuoti, non nulli.
func TestEventDataNullAdded(t *testing.T) {
	for _, added := range []string{"null", "", "{}"} {
		data := (&Service{}).eventData(context.Background(), nil, outboxEvent{Event: "custom.event", Added: json.RawMessage(added)})
		got, err := json.Marshal(data)
		if err != nil || string(got) != "{}" {
			t.Fatalf("added %q: dati %s, errore %v; attesi {}", added, got, err)
		}
	}
}
