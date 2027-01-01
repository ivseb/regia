package registries

import (
	"encoding/json"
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
