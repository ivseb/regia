package flow

import (
	"testing"
	"time"

	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/posture"
)

func day(n int) time.Time { return time.Date(2026, 3, n, 9, 0, 0, 0, time.UTC) }

func waiting(turn string, n int) Waiting {
	return Waiting{DevBranch: devboard.DevBranch{Turn: turn}, Since: day(n)}
}

func TestLinesAreGroupedByWhoTheyWaitFor(t *testing.T) {
	inHouse := &posture.Card{InHouse: true}
	lines := []Line{
		{Title: "Silent", Application: inHouse},
		{Title: "Bought", Application: &posture.Card{}},
		{Title: "Loose service"},
		{Title: "Calm", Services: 1},
		{Title: "Fix", Services: 1, Fix: 1, Waiting: []Waiting{waiting(devboard.TurnFix, 3)}},
		{Title: "Both", Services: 1, Fix: 1, Review: 1, Waiting: []Waiting{waiting(devboard.TurnFix, 1), waiting(devboard.TurnReview, 8)}},
		{Title: "Older", Services: 1, Review: 1, Waiting: []Waiting{waiting(devboard.TurnReview, 2)}},
		{Title: "Broken", Services: 1, Review: 1, Waiting: []Waiting{waiting(devboard.TurnReview, 1)}, Broken: []Broken{{Since: day(9)}}},
	}
	got := settled(lines)
	want := [][2]string{{"Broken", "broken"}, {"Older", "review"}, {"Both", "review"}, {"Fix", "fix"}, {"Calm", "calm"}, {"Silent", "silent"}}
	if len(got) != len(want) {
		t.Fatalf("righe: %d, attese %d", len(got), len(want))
	}
	for i, w := range want {
		if got[i].Title != w[0] || got[i].State != w[1] {
			t.Errorf("riga %d: %s %s, attesa %v", i, got[i].Title, got[i].State, w)
		}
	}
	if both := got[2]; both.Waiting[0].Turn != devboard.TurnReview || !both.Since.Equal(day(8)) {
		t.Errorf("prima si dice ciò che basta guardare: %+v", both)
	}
}

func TestBrokenPartIsNotHiddenByTheOthers(t *testing.T) {
	l := Line{Services: 2, Broken: []Broken{{Since: day(1)}}, brokenResults: []devboard.Result{{At: day(1), Failed: true}}}
	for i := range resultsShown {
		l.Results = append(l.Results, devboard.Result{At: day(10 + i)})
	}
	l.settle()
	if len(l.Results) != 1 || !l.Results[0].Failed {
		t.Errorf("si mostrano gli esiti della parte rotta: %+v", l.Results)
	}
}
