package regulated

import (
	"encoding/json"
	"testing"
	"time"
)

// I gate di partenza si leggono senza campi sconosciuti, e il blocco di fine anno è quello in corso o il prossimo.
func TestStarterGatesYearEndFreeze(t *testing.T) {
	for day, want := range map[string]string{"2027-01-02": "2026-12-22", "2027-01-03": "2027-12-22", "2027-12-30": "2027-12-22"} {
		now, err := time.Parse(time.DateOnly, day)
		if err != nil {
			t.Fatal(err)
		}
		gates, err := starterGates(now)
		if err != nil {
			t.Fatal(err)
		}
		if len(gates) != 2 || gates[0].Policy.Environment != "production" || gates[0].Policy.Mode != "block" {
			t.Fatalf("starter gates: %+v", gates)
		}
		got := ""
		for _, r := range gates[0].Policy.Rules {
			if r.Kind != "window" {
				continue
			}
			var p struct {
				Blackouts []struct{ From string } `json:"blackouts"`
			}
			if err := json.Unmarshal(r.Params, &p); err != nil || len(p.Blackouts) != 1 {
				t.Fatalf("window rule: %s, %v", r.Params, err)
			}
			got = p.Blackouts[0].From
		}
		if got != want {
			t.Errorf("freeze seen on %s starts %s, want %s", day, got, want)
		}
	}
}
