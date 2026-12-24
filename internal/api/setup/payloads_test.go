package setup

import (
	"encoding/json"
	"testing"

	"regia/internal/modules/setup"
)

func TestPayloadContract(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"review", stepReviewPayload{Step: "spaces", Reviewed: true}, `{"step":"spaces","reviewed":true}`},
		{"restore", processRestorePayload{Process: "p", FromVersion: 2}, `{"process":"p","from_version":2}`},
		{"verify", catalogVerifyPayload{Catalog: "c"}, `{"catalog":"c"}`},
		{"assignment", assignmentPayload{Owner: "o", State: "done", Revision: 1}, `{"owner":"o","state":"done","revision":1}`},
		{"partenza", startPayload{Choice: "standard", Finance: true, Models: []string{"m"}, New: 2, Present: 1}, `{"choice":"standard","finance":true,"models":["m"],"new":2,"present":1}`},
		{"modello da riga di comando", modelApplyCLIPayload{Model: "m", CLI: true}, `{"model":"m","cli":true,"lean":null}`},
		{"modello", modelApplyPayload{Model: "m", New: 2, Present: 1}, `{"model":"m","new":2,"present":1}`},
		{"prova", trialPayload{Blocked: 1, Warnings: 3, Ready: false}, `{"blocked":1,"warnings":3,"ready":false}`},
		{"tipo archiviato", typeArchivePayload{Type: "idea", Changed: []string{"archived"}, Model: "x"}, `{"type":"idea","changed":["archived"],"model":"x"}`},
		{"incarichi vuoti", assignmentList{Items: []setup.Assignment{}}, `{"items":[]}`},
		{"modelli", modelList{Items: []modelRow{{Key: "k", Available: true}}}, `{"items":[{"key":"k","available":true,"applied":false}]}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s: %s (%v), atteso %s", c.name, got, err, c.want)
		}
	}
}
