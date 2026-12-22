package demand

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"

	"regia/internal/engine"
)

func TestDefaultPolicyJSON(t *testing.T) {
	checkProvisionJSON(t, defaultPolicy(), []byte(`{
		"outcomes": {"approve":"Pianificazione","reject":"Respinta","defer":"Prioritizzazione"},
		"rules": [
			{"when":{"amount_lte":5000000},"steps":[
				{"approvers":[{"role":"sponsor"}]}
			]},
			{"when":{"amount_lte":25000000},"steps":[
				{"approvers":[{"role":"sponsor"}]},
				{"approvers":[{"role":"pmo"}]}
			]},
			{"when":{},"steps":[
				{"approvers":[{"role":"sponsor"}]},
				{"approvers":[{"role":"pmo"}]},
				{"approvers":[{"body":"investment_committee"}]}
			]}
		]
	}`))
}

func TestSubmissionDetailsJSON(t *testing.T) {
	bundle, err := engine.ParseBundle(starterProcess)
	if err != nil {
		t.Fatal(err)
	}
	w := bundle.Definition
	n := len(w.Gates)
	requireSubmissionDetails(w)

	checkProvisionJSON(t, w.Gates[n:], []byte(`[
		{"key":"descrizione","name":"Descrizione del bisogno","condition":"description: presente",
		 "message":"serve la descrizione del bisogno prima dell'invio"},
		{"key":"unita_richiedente","name":"Unità richiedente","condition":"unit: presente",
		 "message":"serve l'unità richiedente prima dell'invio"}
	]`))
	// Tolti i due controlli, il pacchetto deve coincidere con quello originale.
	w.Gates = w.Gates[:n]
	found := false
	for i, transition := range w.Transitions {
		if transition.Label != "Invia" {
			continue
		}
		found = true
		if !slices.Equal(transition.Gates, []string{"descrizione", "unita_richiedente"}) {
			t.Fatalf("unexpected submission gates: %v", transition.Gates)
		}
		w.Transitions[i].Gates = nil
	}
	if !found {
		t.Fatal("missing submission transition")
	}
	checkProvisionJSON(t, bundle, starterProcess)
}

// Il confronto ignora l'ordine delle chiavi ma distingue omissioni, null e oggetti vuoti.
func checkProvisionJSON(t *testing.T, value any, expected []byte) {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(expected, &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %s, want %s", data, expected)
	}
}
