package demand

import "testing"

func TestConsolidationStart(t *testing.T) {
	start, before := "2027-03-31", "2027-03-30"
	phases := []Phase{{Key: "collect", StartsOn: &before}, {Key: PhaseConsolidate, StartsOn: &start}}
	if d := consolidationStart(phases, before); d == nil || *d != start {
		t.Fatalf("prima del consolidamento: %v", d)
	}
	for _, c := range []struct {
		name   string
		phases []Phase
		today  string
	}{
		{"il giorno stesso si può", phases, start},
		{"senza la data si può sempre", []Phase{{Key: PhaseConsolidate}}, before},
		{"senza la fase si può sempre", phases[:1], before},
	} {
		if d := consolidationStart(c.phases, c.today); d != nil {
			t.Errorf("%s: %v", c.name, *d)
		}
	}
}
