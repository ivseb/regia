package automation

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/element"
)

// I contenuti tipizzati devono produrre lo stesso JSON delle mappe che hanno sostituito: stesse
// chiavi, `null` dove prima c'era nil, chiavi facoltative assenti quando erano assenti.
func TestControlRecordsJSON(t *testing.T) {
	member := "m1"
	run := &element.RuleRun{Rule: core.Rule{Name: "Nome", Key: "k"}, Event: "at:due", Version: 3}
	cases := []struct {
		name string
		got  any
		want string
	}{
		{"rule run senza opzionali", run.Record(), `{"rule":"Nome","key":"k","event":"at:due","version":3}`},
		{"azione senza nota", config.RuleActionRecord{RuleRunRecord: run.Record(), Action: "notify"},
			`{"rule":"Nome","key":"k","event":"at:due","version":3,"action":"notify","note":""}`},
		{"esecuzione senza nota", config.RuleRunAudit{RuleRunRecord: run.Record(), Status: "ok"},
			`{"rule":"Nome","key":"k","event":"at:due","version":3,"status":"ok"}`},
		{"commento", config.RuleCommentAudit{RuleRunRecord: run.Record(), ElementID: "e1"},
			`{"rule":"Nome","key":"k","event":"at:due","version":3,"element_id":"e1"}`},
		{"corpo del commento", config.RuleCommentBody{Format: "markdown", Mentions: []string{}, Rule: "k"},
			`{"format":"markdown","mentions":[],"rule":"k"}`},
		{"webhook senza attore", config.RuleWebhookEnvelope{Event: core.WebhookEvent, ElementID: "e1", WebhookID: "w1", Added: run.Record(),
			At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)},
			`{"event":"automation.rule","element_id":"e1","activity_id":0,"webhook_id":"w1",` +
				`"added":{"rule":"Nome","key":"k","event":"at:due","version":3},"at":"2026-01-02T03:04:05Z"}`},
		{"incarico senza titolari", config.ConfigOwnerAudit{Assignment: "a", Area: "processes", Kind: "", Key: ""},
			`{"assignment":"a","area":"processes","kind":"","key":"","member":null,"group":null,"holder_unit":null}`},
		{"incarico con motivazione", config.ConfigOwnerAudit{Assignment: "a", Area: "x", Member: &member, ByAdminReason: "r"},
			`{"assignment":"a","area":"x","kind":"","key":"","member":"m1","group":null,"holder_unit":null,"by_admin_reason":"r"}`},
		{"riservatezza senza elenchi", config.ConfidentialAdded{Change: "on"}, `{"change":"on","members":null,"groups":null}`},
		{"correzione di fase", config.PhaseCorrectedAdded{Name: "A", Comment: "c", Corrected: true}, `{"name":"A","comment":"c","corrected":true}`},
		{"quattro occhi saltati", config.FourEyesSkippedAudit{SensitiveKind: "s", Area: "a", Kind: "", Key: "k", FourEyes: "skipped"},
			`{"sensitive_kind":"s","area":"a","kind":"","key":"k","four_eyes":"skipped","reason":""}`},
		{"proposta senza sostituite", config.ProposalCreatedAudit{SensitiveKind: "s", Area: "a", Key: "k", Title: "t", Superseded: []string{}},
			`{"sensitive_kind":"s","area":"a","kind":"","key":"k","title":"t","superseded":[]}`},
		{"decisione con nota vuota", config.ProposalDecidedNotice{Event: "approved", ProposalID: "p", SensitiveKind: "s", Title: "t", By: "b"},
			`{"event":"approved","proposal_id":"p","sensitive_kind":"s","title":"t","by":"b","note":""}`},
	}
	for _, c := range cases {
		b, err := json.Marshal(c.got)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var got, want any
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if err := json.Unmarshal([]byte(c.want), &want); err != nil {
			t.Fatalf("%s: atteso non valido: %v", c.name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: JSON %s, atteso %s", c.name, b, c.want)
		}
	}
}
