package elements

import (
	"encoding/json"
	"testing"

	"regia/internal/engine"
)

// I contenuti del registro e le risposte restano quelli delle vecchie mappe.
func TestElementDTOJSONContract(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"storia vuota", historyResponse{Items: []engine.Activity{}}, `{"items":[]}`},
		{"eliminazione", deleteElementAudit{Key: "DEM-1", Title: "t", RelationsRemoved: 0}, `{"key":"DEM-1","title":"t","relations_removed":0}`},
		{"ruolo assegnato senza motivo", stakeholderAddAudit{Key: "K", Role: "r", MemberID: "m"},
			`{"key":"K","role":"r","member_id":"m","group_id":"","replace":false}`},
		{"ruolo assegnato con motivo", stakeholderAddAudit{Key: "K", Role: "r", Replace: true, Reason: "x"},
			`{"key":"K","role":"r","member_id":"","group_id":"","replace":true,"reason":"x"}`},
		{"ruolo tolto", stakeholderRemoveAudit{Key: "K", Role: "r"}, `{"key":"K","role":"r","member_id":"","group_id":"","reason":""}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}
