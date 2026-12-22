package portfolio

import (
	"encoding/json"
	"testing"
)

func TestAuditPayloadContract(t *testing.T) {
	budget := int64(500)
	cases := []struct {
		in   any
		want string
	}{
		{valueDecidedPayload{Checkpoint: 30, RequestID: "a", Outcome: "ok"}, `{"checkpoint":30,"request_id":"a","outcome":"ok"}`},
		{scenarioSavedPayload{Name: "n", Cut: 3, BudgetCents: &budget}, `{"name":"n","cut":3,"budget_cents":500}`},
		{scenarioSavedPayload{Name: "n"}, `{"name":"n","cut":0,"budget_cents":null}`},
		{settingsPayload{ExcludedPhases: []string{"Bozza"}, RankRoles: []string{}}, `{"budget_cents":null,"estimate_basis":"","excluded_phases":["Bozza"],"mandatory_first":false,"rank_roles":[]}`},
		{rankPayload{From: 2, To: 1, Manual: true, ReasonLength: 5}, `{"from":2,"manual":true,"reason_length":5,"to":1}`},
		{rankAdded{Position: 1, Reason: "r"}, `{"position":1,"reason":"r"}`},
		{rankRemoved{Position: 2}, `{"position":2}`},
		{scorecardDraftPayload{Key: "k", Criteria: 3}, `{"criteria":3,"key":"k"}`},
		{scorecardKeyPayload{Key: "k"}, `{"key":"k"}`},
		{scorecardPublishPayload{Key: "k", Version: 2}, `{"key":"k","version":2}`},
		{scoreAdded{Comment: "c", Total: 62.5, Version: 1}, `{"comment":"c","total":62.5,"version":1}`},
		{scoreRemoved{Total: 40}, `{"total":40}`},
		{scorePayload{ResultID: "r", ScorecardID: "s", Total: 70, Version: 1}, `{"result_id":"r","scorecard_id":"s","total":70,"version":1}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s (%v), atteso %s", got, err, c.want)
		}
	}
}

func TestScenarioContract(t *testing.T) {
	got, err := json.Marshal(Scenario{ID: "s", Name: "n", ItemKeys: []string{}})
	want := `{"id":"s","name":"n","cut":0,"budget_cents":null,"item_keys":[],"created_by":null,"created_at":"0001-01-01T00:00:00Z"}`
	if err != nil || string(got) != want {
		t.Errorf("%s (%v)", got, err)
	}
}
