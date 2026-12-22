package elements

import (
	"encoding/json"
	"testing"

	"regia/internal/engine"
	"regia/internal/platform/admin"
)

// Il JSON delle risposte dei campi e dei tipi resta quello delle vecchie mappe: stesse chiavi, `[]` per
// le liste vuote e `null` per quelle assenti.
func TestFieldResponsesJSON(t *testing.T) {
	cases := []struct {
		name string
		v    any
		want string
	}{
		{"campi assenti", fieldListResponse{}, `{"items":null}`},
		{"campi interrogabili assenti", queryFieldsResponse{}, `{"items":null}`},
		{"gruppi vuoti", groupListResponse{Items: []admin.GroupRef{}}, `{"items":[]}`},
		{"tipi", typeListResponse{Items: []engine.TypeConfig{}, CreatableModules: []string{"work"}}, `{"items":[],"creatable_modules":["work"]}`},
		{"import di prova", importFieldsResponse{DryRun: true}, `{"report":null,"dry_run":true}`},
		{"blocchi", elementLocksResponse{Proposal: []engine.TypeLockItem{}}, `{"locks":null,"proposal":[]}`},
		{"etichette", stateLabelsResponse{Items: map[string]map[string]string{"Aperta": {"en": "Open"}}}, `{"items":{"Aperta":{"en":"Open"}}}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.v)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if string(got) != c.want {
			t.Errorf("%s: %s, atteso %s", c.name, got, c.want)
		}
	}
}
