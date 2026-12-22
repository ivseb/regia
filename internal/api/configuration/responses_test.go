package configuration

import (
	"encoding/json"
	"testing"
	"time"

	"regia/internal/engine"
)

func jsonOf(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Le stringhe attese sono quelle che producevano le mappe sostituite (chiavi in ordine alfabetico).
func TestResponsesJSONContract(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	seq := int64(9)
	days := 30
	id, hash, num := "d1", "h1", 3
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"items nulli", itemsOut[int]{}, `{"items":null}`},
		{"items vuoti", itemsOut[int]{Items: []int{}}, `{"items":[]}`},
		{"proposta", proposedOut{Proposed: true, ProposalID: "p1"}, `{"proposal_id":"p1","proposed":true}`},
		{"audit", auditItemsOut{Items: []configAuditItem{}, CanAudit: true}, `{"can_audit":true,"items":[]}`},
		{"ripristino anteprima", restoreResult{Action: "a", Area: "x", At: at, Newer: 1, Seq: 9},
			`{"action":"a","area":"x","at":"2026-01-02T03:04:05Z","changes":null,"newer":1,"restored":false,"seq":9}`},
		{"ripristino proposto", restoreResult{Action: "a", At: at, Changes: []RestoreChange{}, ProposalID: "p", Proposed: true},
			`{"action":"a","area":"","at":"2026-01-02T03:04:05Z","changes":[],"newer":0,"proposal_id":"p","proposed":true,"restored":false,"seq":0}`},
		{"pagina senza seguito", auditPageOut{}, `{"actors":null,"entities":null,"items":null,"restorable":null}`},
		{"pagina con seguito", auditPageOut{NextBefore: &seq, Restorable: []int64{}}, `{"actors":null,"entities":null,"items":null,"next_before":9,"restorable":[]}`},
		{"versione", versionOut{Version: 4}, `{"version":4}`},
		{"approvatori", approversOut[string]{Approvers: []string{"a"}}, `{"approvers":["a"]}`},
		{"approvatori nulli", approversOut[string]{}, `{"approvers":null}`},
		{"evidenze", itemsOut[evidenceRowOut]{Items: []evidenceRowOut{{Key: "k"}, {Key: "j", ValidDays: &days, ProductionOnly: true}}},
			`{"items":[{"key":"k","production_only":false,"valid_days":null},{"key":"j","production_only":true,"valid_days":30}]}`},
		{"bozza assente", processDraftOut{}, `{"draft":null}`},
		{"bozza", processDraftOut{Draft: &id, Number: &num, Hash: &hash}, `{"draft":"d1","hash":"h1","number":3}`},
		{"pubblicazione", processPublishOut{Problems: []engine.Problem{}}, `{"problems":[],"process":null}`},
	}
	for _, c := range cases {
		if got := jsonOf(t, c.got); got != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
