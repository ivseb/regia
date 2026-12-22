package remedy

import (
	"testing"
	"time"

	"regia/internal/modules/devsecops/vulns"
)

func TestCampaignDeadlineDoesNotRestart(t *testing.T) {
	t0 := time.Date(2026, 1, 5, 8, 0, 0, 0, time.UTC)
	later := t0.Add(4 * 24 * time.Hour)
	earlier := t0.Add(24 * time.Hour)
	critical := campaignFinding{first: t0, stage: "open", severity: "critical", due: &later}
	for _, check := range []struct {
		name     string
		elapsed  time.Duration
		findings []campaignFinding
		due      time.Time
		rule     string
	}{
		{"dodici ore residue", 36 * time.Hour, []campaignFinding{critical}, t0.Add(48 * time.Hour), "sample48"},
		{"gia scaduta", 60 * time.Hour, []campaignFinding{critical}, t0.Add(48 * time.Hour), "sample48"},
		{"SLA scaduto prioritario", 36 * time.Hour, []campaignFinding{critical, {first: t0, stage: "taken", severity: "high", due: &earlier}}, earlier, "sla"},
		{"deroga e chiusura escluse", 36 * time.Hour, []campaignFinding{{first: t0, stage: "exception", severity: "critical", due: &earlier}, {first: t0, stage: "closed", severity: "critical", due: &earlier}, {first: t0, stage: "in_progress", severity: "high", due: &later}}, later, "sla"},
		{"solo proposta di piano", 36 * time.Hour, []campaignFinding{{first: t0, stage: "open", severity: "medium"}}, t0.Add((36 + 14*24) * time.Hour), "planning"},
	} {
		t.Run(check.name, func(t *testing.T) {
			got := campaignReference(check.findings, t0.Add(check.elapsed))
			if got.Rule != check.rule || !got.DueAt.Equal(check.due) {
				t.Fatalf("riferimento inatteso: %+v", got)
			}
		})
	}
}

func TestPriorityCountsIgnoreHiddenDuplicates(t *testing.T) {
	x := InterventionList{Counts: map[string]int{}, Items: []Intervention{
		{State: InterventionTodo, ServiceID: "1", tally: vulns.VulnTally{"A": "medium"}},
		{State: InterventionReady, ServiceID: "1", Important: true, tally: vulns.VulnTally{"A": "medium"}},
		{State: InterventionReady, ServiceID: "2", Important: true, tally: vulns.VulnTally{"A": "medium"}},
	}}
	x.countOnce()
	if x.Items[0].Distinct != 1 || x.Items[1].Distinct != 0 || x.Items[1].PriorityDistinct != 1 || x.Items[2].PriorityDistinct != 1 {
		t.Fatalf("conto atteso di due CVE per servizio in entrambe le viste: %+v", x)
	}
}
