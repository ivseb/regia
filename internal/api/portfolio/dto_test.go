package portfolio

import (
	"encoding/json"
	"testing"
	"time"

	"regia/internal/modules/portfolio"
)

func TestOutcomeViewContract(t *testing.T) {
	got, err := json.Marshal(outcomeView{Created: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)})
	want := `{"admin":false,"can_decide":false,"can_plan":false,"created":"2026-01-02T03:04:05Z","formal":false,"office":false,"plan":null,"production":null}`
	if err != nil || string(got) != want {
		t.Errorf("%s (%v)", got, err)
	}
}

func TestListsContract(t *testing.T) {
	cases := []struct {
		in   any
		want string
	}{
		{checkpointList{Items: []portfolio.CheckpointReminder{}}, `{"items":[]}`},
		{checkpointList{Items: []portfolio.CheckpointReminder{{ID: "x", Key: "K", Metric: "m", Day: 30, Due: "2026-01-01"}}}, `{"items":[{"key":"K","metric":"m","day":30,"due":"2026-01-01","review":false}]}`},
		{scorecardList{}, `{"items":null}`},
		{outcomeAudit{Checkpoint: 30, Revision: 2}, `{"baseline":null,"checkpoint":30,"metric":"","owner":"","revision":2,"start":"","target":null}`},
	}
	for _, c := range cases {
		got, err := json.Marshal(c.in)
		if err != nil || string(got) != c.want {
			t.Errorf("%s (%v), atteso %s", got, err, c.want)
		}
	}
}
