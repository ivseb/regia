package demand

import (
	"encoding/json"
	"reflect"
	"testing"
)

func checkCampaignJSON(t *testing.T, payload any, want string) {
	t.Helper()
	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	var gotFields, wantFields map[string]json.RawMessage
	if err := json.Unmarshal(data, &gotFields); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &wantFields); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(gotFields, wantFields) {
		t.Errorf("got %s, want %s", data, want)
	}
}

func TestCampaignAuditJSON(t *testing.T) {
	checkCampaignJSON(t, campaignCreated{Title: "Plan", FiscalYear: "2026"},
		`{"title":"Plan","fiscal_year":"2026"}`)
	checkCampaignJSON(t, campaignChanges{}, `{}`)
	checkCampaignJSON(t, campaignChanges{Title: new("Plan"), GroupField: new(""), SubgroupField: new("team"), Note: true, Phases: new(2)},
		`{"title":"Plan","group_field":"","subgroup_field":"team","note":true,"phases":2}`)
	checkCampaignJSON(t, campaignOpened{}, `{"invited":0}`)
	checkCampaignJSON(t, campaignInvite{MemberID: "m"}, `{"member_id":"m"}`)
	checkCampaignJSON(t, campaignInvite{MemberID: "m", Group: new("g")}, `{"member_id":"m","group":"g"}`)
	checkCampaignJSON(t, campaignDeadline{Phase: "collect", DueOn: "2026-03-16"},
		`{"phase":"collect","due_on":"2026-03-16"}`)
	checkCampaignJSON(t, campaignDeadline{Phase: "collect", DueOn: "2026-03-16", Group: new("g"), Subgroup: new("s")},
		`{"phase":"collect","due_on":"2026-03-16","group":"g","subgroup":"s"}`)
	checkCampaignJSON(t, campaignRemoval{Removed: "id"}, `{"removed":"id"}`)
	checkCampaignJSON(t, campaignRequestsAdded{RequestsAdded: 2}, `{"requests_added":2}`)
	checkCampaignJSON(t, campaignRequestRemoved{RequestRemoved: "R-1"}, `{"request_removed":"R-1"}`)
	checkCampaignJSON(t, campaignWorkshop{WorkshopMeeting: "m", Requests: 3}, `{"workshop_meeting":"m","requests":3}`)

	b := Baseline{ID: "b", Items: 3, TotalCents: 9007199254740993}
	checkCampaignJSON(t, b.auditData(), `{"baseline_id":"b","requests":3,"total_cents":9007199254740993}`)
	checkCampaignJSON(t, campaignClosed{}, `{"baseline_id":"","requests":0,"total_cents":0,"inside":0,"moved":0,"skipped":0}`)
	checkCampaignJSON(t, campaignClosed{campaignBaseline: b.auditData(), Inside: 1, Moved: 2, Skipped: 0, Early: true},
		`{"baseline_id":"b","requests":3,"total_cents":9007199254740993,"inside":1,"moved":2,"skipped":0,"early":true}`)
}

func TestCampaignNotificationJSON(t *testing.T) {
	x := Campaign{ID: "c", Title: "Plan", FiscalYear: "2026"}
	checkCampaignJSON(t, x.notification("campaign_open"),
		`{"event":"campaign_open","campaign_id":"c","campaign":"Plan","year":"2026"}`)
	x.CurrentPhase = &Phase{Label: "Collect"}
	invite := x.notification("campaign_invite")
	invite.Group = new("")
	checkCampaignJSON(t, invite,
		`{"event":"campaign_invite","campaign_id":"c","campaign":"Plan","year":"2026","phase":"Collect","group":""}`)

	x.CurrentPhase.EndsOn = new("2026-03-15")
	d := Deadline{PhaseLabel: "Estimate", DueOn: "2026-03-16"}
	checkCampaignJSON(t, x.reminder(d, 0),
		`{"event":"campaign_reminder","campaign_id":"c","campaign":"Plan","year":"2026","phase":"Estimate",
		"until":"2026-03-15","due":"2026-03-16","days_left":0,"incomplete":0}`)
	x.CurrentPhase = nil
	d.GroupLabel, d.Incomplete = "Team", 2
	checkCampaignJSON(t, x.reminder(d, -1),
		`{"event":"campaign_reminder","campaign_id":"c","campaign":"Plan","year":"2026","phase":"Estimate",
		"due":"2026-03-16","days_left":-1,"incomplete":2,"group":"Team"}`)
}

func TestCampaignOutcomeJSON(t *testing.T) {
	x := Campaign{ID: "c", Title: "Plan"}
	checkCampaignJSON(t, x.outcome(CensusItem{Inside: true, AskedCents: 10, LaterAsked: 5, AmountCents: 8, LaterCents: 2, Note: "No photos"}),
		`{"event":"campaign_won","campaign_id":"c","campaign":"Plan","amount_cents":8,"later_cents":2,"asked_cents":10,"note":"No photos"}`)
	checkCampaignJSON(t, x.outcome(CensusItem{NotNow: true, AskedCents: 10, Note: "No benefit yet"}),
		`{"event":"campaign_left_out","campaign_id":"c","campaign":"Plan","asked_cents":10,"note":"No benefit yet"}`)
	// Oltre il budget la nota dice che cosa si toglieva per farla entrare: non è il perché è rimasta fuori.
	checkCampaignJSON(t, x.outcome(CensusItem{AskedCents: 10, AmountCents: 8, Note: "No photos"}),
		`{"event":"campaign_left_out","campaign_id":"c","campaign":"Plan","asked_cents":10}`)
}
