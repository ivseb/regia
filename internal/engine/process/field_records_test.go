package process

import (
	"encoding/json"
	"testing"

	"regia/internal/engine/fields"
)

// I dati del registro restano quelli delle vecchie mappe: stesse chiavi e stessi tipi.
func TestFieldAuditPayloadsJSON(t *testing.T) {
	cases := []struct {
		v    any
		want string
	}{
		{fields.FieldCreateAudit{Key: "k", DataType: "enum", Multi: true}, `{"key":"k","data_type":"enum","multi":true}`},
		{fields.FieldChangeAudit{Key: "k", Changed: []string{}}, `{"key":"k","changed":[]}`},
		{fields.FieldOptionsAudit{Key: "k", Options: 2}, `{"key":"k","options":2,"removed":0,"archived":0}`},
		{fields.FieldAssocAudit{Key: "k", Type: "demand", New: true}, `{"key":"k","type":"demand","new":true,"required":false,"required_from":"","editable_until":"","visible_when":"","section":""}`},
		{fields.LockAudit{Type: "demand", Key: "k", Kind: "field"}, `{"type":"demand","key":"k","kind":"field","from":"","until":""}`},
		{fields.LockProposalAudit{Type: "demand", Locks: map[string]string{}}, `{"type":"demand","accepted":false,"locks":{}}`},
		{fields.ImportAudit{Created: []string{"a"}, Updated: []string{}}, `{"created":["a"],"updated":[],"associations":0}`},
		{typeCreateAudit{Type: "t", Module: "work"}, `{"type":"t","module":"work"}`},
		{typeUpdateAudit{Type: "t", Changed: []string{"name"}}, `{"type":"t","changed":["name"]}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%T: %s, atteso %s", c.v, got, c.want)
		}
	}
}
