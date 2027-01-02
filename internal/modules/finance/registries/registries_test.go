package registries

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestFundingSourceAuditOmitsPreviousNameWhenUnchanged(t *testing.T) {
	for want, rec := range map[string]fundingSourceAudit{
		`{"name":"A","active":true}`:                      {Name: "A", Active: true},
		`{"name":"B","active":false,"previous_name":"A"}`: {Name: "B", PreviousName: "A"},
	} {
		got, err := json.Marshal(rec)
		if err != nil || string(got) != want {
			t.Errorf("%s %v, atteso %s", got, err, want)
		}
	}
}

func TestCompact(t *testing.T) {
	a, empty, b := "a", "", "b"
	got := compact(&a, nil, &empty, &b)
	if fmt.Sprint(got) != "[a b]" {
		t.Errorf("compact = %v; atteso [a b]", got)
	}
	if len(compact()) != 0 || len(compact(nil, &empty)) != 0 {
		t.Error("compact senza valori deve restituire un elenco vuoto")
	}
}

func TestRateAuditKeepsEmptyFields(t *testing.T) {
	member := "m1"
	want := `{"member_id":"m1","role_key":null,"valid_from":"2026-01-01","valid_to":null}`
	if b, err := json.Marshal(rateAudit{MemberID: &member, ValidFrom: "2026-01-01"}); err != nil || string(b) != want {
		t.Errorf("rate: %s (%v), atteso %s", b, err, want)
	}
}
