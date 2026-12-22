package demand

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"regia/internal/ai"
	"regia/internal/api/shared"
	"regia/internal/modules/demand"
)

func TestDemandResponseJSON(t *testing.T) {
	tests := []struct {
		name string
		out  any
		want string
	}{
		{"missing campaign", currentCampaignOut{}, `{"campaign":null}`},
		{"empty list", itemsOut[*demand.Campaign]{Items: []*demand.Campaign{}}, `{"items":[]}`},
		{"nil list", itemsOut[demand.Baseline]{}, `{"items":null}`},
		{"no additions", campaignAddRequestsOut{}, `{"added":0}`},
		{"choices", campaignGroupsOut{
			Groups:    []demand.GroupChoice{{Value: "g", Label: "G"}},
			Subgroups: []demand.GroupChoice{},
		}, `{"groups":[{"value":"g","label":"G"}],"subgroups":[]}`},
		{"missing analysis", intakeOut{}, `{"analysis":null}`},
		{"running analysis", intakeOut{Analysis: &ai.Intake{State: "running"}},
			`{"analysis":{"state":"running","risk":null,"impacts":0,"open":0,"created_at":"0001-01-01T00:00:00Z"}}`},
		{"private identifiers", itemsOut[awaitedEstimate]{Items: []awaitedEstimate{{
			Key: "I-1", Application: "A", Team: "T", id: "i", memberID: "m",
		}}}, `{"items":[{"key":"I-1","application":"A","team":"T","who":"","nudged":false,"can_nudge":false}]}`},
		{"all discarded", impactDecisionOut{
			Created: []impAICreated{}, Failed: []impAIFailed{}, Discarded: 1,
			Proposals: remainingProposals([]ai.ImpactProposal{{ID: "a"}}, map[string]bool{"a": true}),
		}, `{"created":[],"failed":[],"discarded":1,"proposals":[]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			shared.WriteJSON(w, http.StatusOK, tt.out)
			if got := strings.TrimSpace(w.Body.String()); got != tt.want {
				t.Fatalf("got %s, want %s", got, tt.want)
			}
		})
	}
}

func TestDemandRequestJSON(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		dst, want any
	}{
		{"candidates", `{"refs":["R-1"],"all":true}`, &campaignAddRequestsInput{}, &campaignAddRequestsInput{Refs: []string{"R-1"}, All: true}},
		{"baseline", `{"note":"n"}`, &campaignBaselineInput{}, &campaignBaselineInput{Note: "n"}},
		{"risk", `{"accept":true}`, &intakeRiskInput{}, &intakeRiskInput{Accept: true}},
		{"impacts", `{"accept":[{"id":"a","change_kind":null}],"discard":["b"]}`, &impactDecisionInput{},
			&impactDecisionInput{Accept: []impAIAccept{{ID: "a"}}, Discard: []string{"b"}}},
		{"backtest", `{"limit":10}`, &impactBacktestInput{}, &impactBacktestInput{Limit: 10}},
		{"budget", `{"mode":"manual"}`, &budgetCheckInput{}, &budgetCheckInput{Mode: "manual"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tt.body))
			r.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			if !shared.DecodeJSON(w, r, tt.dst) {
				t.Fatal(w.Body.String())
			}
			if !reflect.DeepEqual(tt.dst, tt.want) {
				t.Fatalf("got %#v, want %#v", tt.dst, tt.want)
			}
		})
	}
}

func TestDemandInputProblemDetail(t *testing.T) {
	decode := func(dst any) string {
		r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"accept":1}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		if shared.DecodeJSON(w, r, dst) || w.Code != http.StatusBadRequest {
			t.Fatalf("unexpected status %d", w.Code)
		}
		return w.Body.String()
	}
	want := decode(&struct {
		Accept bool `json:"accept"`
	}{})
	if got := decode(&intakeRiskInput{}); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
