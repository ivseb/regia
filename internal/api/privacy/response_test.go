package privacy

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/privacy"
)

// Le risposte con più parti mantengono le chiavi delle vecchie mappe.
func TestResponsesKeepKeys(t *testing.T) {
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"trattamenti", treatmentsResponse{Items: []privacy.Treatment{}, LegalBases: []legalBase{{Key: "consent", Name: "Consenso"}}},
			`{"items":[],"legal_bases":[{"key":"consent","name":"Consenso"}]}`},
		{"DPIA", dpiasResponse{Items: []privacy.DPIAItem{}}, `{"items":[]}`},
		{"violazioni", breachesResponse{Items: []privacy.Breach{}, Hours: 72, IncidentManagers: []string{"A"}},
			`{"items":[],"hours":72,"incident_managers":["A"]}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.got)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, b, c.want)
		}
	}
}
