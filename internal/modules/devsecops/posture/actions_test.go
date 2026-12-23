package posture

import (
	"testing"
	"time"

	"regia/internal/modules/devsecops/internal/posturesql"
)

func TestAskState(t *testing.T) {
	now := time.Date(2026, 12, 24, 9, 0, 0, 0, time.UTC)
	ago := func(days int) *time.Time { d := now.AddDate(0, 0, -days); return &d }
	for _, c := range []struct {
		name         string
		ask          Ask
		state, waits string
	}{
		{"appena mandata", Ask{}, StateSent, WaitsOwner},
		{"presa in carico", Ask{TakenAt: ago(1)}, StateTaken, WaitsOwner},
		{"chiede tempo", Ask{TakenAt: ago(1), Wanted: "2027-01-10"}, StateTime, WaitsSecurity},
		{"fatta oggi", Ask{TakenAt: ago(3), DoneAt: ago(0)}, StateDone, WaitsCheck},
		{"fatta da troppo", Ask{TakenAt: ago(20), DoneAt: ago(8)}, StateUnconfirmed, WaitsSecurity},
		{"c'è ancora", Ask{TakenAt: ago(3), FoundAt: ago(1)}, StateBack, WaitsOwner},
		{"ha risposto", Ask{AnsweredAt: ago(1)}, StateAnswered, WaitsSecurity},
		{"chiusa", Ask{DoneAt: ago(9), ClosedAt: ago(1)}, StateClosed, ""},
	} {
		if state, waits := c.ask.state(now); state != c.state || waits != c.waits {
			t.Errorf("%s: %s, tocca a %q; attesi %s e %q", c.name, state, waits, c.state, c.waits)
		}
	}
}

// Un problema c'è finché gira da qualche parte o si conta ancora; se qualcuno ha accettato il rischio non resta da fare.
func TestStandingLeft(t *testing.T) {
	s := &standing{
		running: map[string]map[string]posturesql.ProblemsRunningRow{"a": {"CVE-1": {Environments: []string{"collaudo"}, Closed: true}}},
		stages:  map[string]map[string]posturesql.ProblemStagesRow{"a": {"CVE-2": {Open: true}, "CVE-3": {Decided: true}}},
		checked: map[string]*time.Time{},
	}
	r := s.left("a", []askProblem{{CVE: "CVE-1"}, {CVE: "CVE-1", Package: "altro"}, {CVE: "CVE-2"}, {CVE: "CVE-3"}, {CVE: "CVE-4"}})
	if r.count != 2 || len(r.where) != 1 || r.where[0] != "collaudo" || !r.decided {
		t.Errorf("restano %+v; attesi due problemi, uno in collaudo", r)
	}
	if r := s.left("a", nil); r.count != 2 {
		t.Errorf("senza elenco dei problemi si guardano tutti: %+v", r)
	}
	if r := s.left("a", []askProblem{{CVE: "CVE-4"}}); r.count != 0 || r.decided {
		t.Errorf("un problema che nessuno trova più è corretto: %+v", r)
	}
}
