package deadlines

import (
	"slices"
	"testing"
)

func TestQueueOffersEveryBodyWhateverTheFilters(t *testing.T) {
	rows := []Item{
		{Kind: KindWaiver, Key: "DER-1", Body: "Comitato rischi e controlli", BodyID: "b1", Status: statusInForce, DaysLeft: 10},
		{Kind: KindException, Key: "EV-1", Body: "Comitato rischi e controlli", BodyID: "b1", Status: statusOverdue, DaysLeft: -2},
		{Kind: KindWaiver, Key: "DER-2", Body: "CAB", Status: statusInForce, DaysLeft: 200},
		{Kind: KindReview, Key: "RSK-1", Status: statusDaFare, DaysLeft: 5},
	}
	both := []Body{{Value: "b1", Name: "Comitato rischi e controlli"}, {Value: "CAB", Name: "CAB"}}
	for _, c := range []struct {
		name    string
		filter  Filter
		keys    []string
		waivers int
	}{
		{"no filter", Filter{}, []string{"DER-1", "EV-1", "DER-2", "RSK-1"}, 2},
		{"a body by id", Filter{Body: "b1"}, []string{"DER-1", "EV-1"}, 1},
		{"a body known only by name", Filter{Body: "CAB"}, []string{"DER-2"}, 1},
		{"kind, status and window", Filter{Kind: KindWaiver, Status: statusInForce, Within: 30}, []string{"DER-1"}, 1},
		{"nothing left", Filter{Body: "b1", Within: 30, Kind: KindReview}, nil, 1},
	} {
		q := &Queue{Counts: map[string]int{}}
		for _, it := range rows {
			q.add(it, c.filter)
		}
		var keys []string
		for _, it := range q.Items {
			keys = append(keys, it.Key)
		}
		if !slices.Equal(keys, c.keys) || q.Counts[KindWaiver] != c.waivers {
			t.Errorf("%s: %v with %d waivers, want %v with %d", c.name, keys, q.Counts[KindWaiver], c.keys, c.waivers)
		}
		if !slices.Equal(q.Bodies, both) {
			t.Errorf("%s: bodies %v, want %v", c.name, q.Bodies, both)
		}
	}
}
