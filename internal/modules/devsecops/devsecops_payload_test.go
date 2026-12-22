package devsecops

import (
	"encoding/json"
	"reflect"
	"testing"

	"regia/internal/modules/devsecops/deploy"
)

// Il registro e la storia leggono le chiavi dei payload: le struct devono produrre lo stesso JSON
// delle mappe che sostituiscono, compresi i valori nulli, le liste vuote e le chiavi assenti.
func TestDeployPayloadsKeepJSONContract(t *testing.T) {
	yes, ord, kind := true, 20, "testing"
	merged, env := 0, "env-1"
	cases := []struct {
		name string
		got  any
		want map[string]any
	}{
		{"ambiente con campi assenti", deploy.EnvironmentUpdateAudit{Production: &yes, Ordinal: &ord, Kind: &kind},
			map[string]any{"production": true, "ordinal": float64(20), "kind": "testing", "ignored": nil, "aliases": nil}},
		{"ambiente con alias vuoti", deploy.EnvironmentUpdateAudit{Aliases: []string{}},
			map[string]any{"production": nil, "ordinal": nil, "kind": nil, "ignored": nil, "aliases": []any{}}},
		{"rinumerazione a mano senza unione", deploy.ChangeRenumberAudit{Number: "CHG2", Previous: "CHG1"},
			map[string]any{"number": "CHG2", "previous": "CHG1"}},
		{"rinumerazione con zero unioni", deploy.ChangeRenumberAudit{Number: "CHG2", Previous: "CHG1", Merged: &merged},
			map[string]any{"number": "CHG2", "previous": "CHG1", "merged": float64(0)}},
		{"rilascio senza ambiente", deploy.ReleaseAudit{Service: "s", Change: "c", Request: "r", Created: true, Checks: 3},
			map[string]any{"service": "s", "environment": nil, "change": "c", "request": "r", "created": true, "checks": float64(3)}},
		{"rilascio con ambiente", deploy.ReleaseAudit{Service: "s", Environment: &env},
			map[string]any{"service": "s", "environment": "env-1", "change": "", "request": "", "created": false, "checks": float64(0)}},
		{"deploy senza change", deploy.DeploymentAudit{Service: "s", Environment: "e", Status: "failed"},
			map[string]any{"service": "s", "environment": "e", "status": "failed", "change": nil}},
		{"change con alias vuoti", deploy.ChangeCreateAudit{Number: "CHG1", Aliases: []string{}},
			map[string]any{"number": "CHG1", "aliases": []any{}}},
		{"candidata senza change", deploy.ReleaseCandidateAudit{Service: "s", Version: "1.0", State: "approved"},
			map[string]any{"service": "s", "version": "1.0", "state": "approved", "change": nil}},
		{"servizio associato", deploy.ServiceMapAudit{From: "", To: "app", Source: "manual"},
			map[string]any{"from": "", "to": "app", "source": "manual"}},
	}
	for _, c := range cases {
		raw, err := json.Marshal(c.got)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %s, atteso %v", c.name, raw, c.want)
		}
	}
}
