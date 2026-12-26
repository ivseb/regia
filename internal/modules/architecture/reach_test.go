package architecture

import (
	"slices"
	"testing"
)

func reachGraph() *Graph {
	return &Graph{
		Nodes: []Node{{ID: "core"}, {ID: "gateway"}, {ID: "portal"}, {ID: "bus"}, {ID: "timeline"}, {ID: "archive"}, {ID: "other"}, {ID: "claims", Type: CapabilityType}},
		EdgeTypes: []EdgeType{
			{Key: "calls", OutwardName: "chiama", InwardName: "è chiamata da", Category: catDependency, ImpactDirection: "forward"},
			{Key: "sends", OutwardName: "invia eventi a", InwardName: "riceve eventi da", Category: catDependency, ImpactDirection: "reverse"},
			{Key: "supports", Category: catCapability, ImpactDirection: "forward"},
		},
		Edges: []Edge{
			{Type: "calls", Source: "gateway", Target: "core"}, {Type: "calls", Source: "portal", Target: "gateway"},
			{Type: "sends", Source: "core", Target: "bus"}, {Type: "sends", Source: "bus", Target: "timeline"},
			{Type: "calls", Source: "core", Target: "archive"}, {Type: "calls", Source: "timeline", Target: "core"},
			{Type: "supports", Source: "other", Target: "claims"}, {Type: "supports", Source: "core", Target: "claims"},
		},
	}
}

func levels(r *Reach) map[string]int {
	out := map[string]int{}
	for _, n := range r.Nodes {
		out[n.ID] = n.Level
	}
	return out
}

func TestReachFollowsDependenciesBothByCallAndByEvent(t *testing.T) {
	g := reachGraph()
	onlyDependencies(g)
	r := reachIn(g, []string{"core", "missing"})
	got := levels(r)
	want := map[string]int{"core": 0, "gateway": 1, "portal": 2, "bus": 1, "timeline": 1, "archive": 1}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for id, level := range want {
		if got[id] != level {
			t.Fatalf("%s: %d, atteso %d", id, got[id], level)
		}
	}
	archive := r.Nodes[slices.IndexFunc(r.Nodes, func(n ReachNode) bool { return n.ID == "archive" })]
	if !archive.Needed || archive.From != "core" || archive.Via != "chiama" {
		t.Fatal(archive)
	}
	if len(r.Links) != 6 || r.More {
		t.Fatal(r.Links, r.More)
	}
}

// Una tappa che chi chiede non può vedere non interrompe la strada e non dà il suo nome.
func TestReachCountsWhatThePersonCannotSee(t *testing.T) {
	g := reachGraph()
	onlyDependencies(g)
	r := reachIn(g, []string{"core"})
	r.hide([]string{"core", "portal", "bus"})
	if r.Hidden != 3 || len(r.Nodes) != 3 || len(r.Links) != 1 {
		t.Fatal(r)
	}
	for _, n := range r.Nodes {
		if n.ID == "portal" && (n.From != "" || n.Via != "" || n.Level != 2) {
			t.Fatal(n)
		}
	}
}

func TestReachStopsAtTheLimit(t *testing.T) {
	g := reachGraph()
	for i := range ReachMax {
		id := "app" + string(rune('a'+i))
		g.Nodes = append(g.Nodes, Node{ID: id})
		g.Edges = append(g.Edges, Edge{Type: "calls", Source: id, Target: "core"})
	}
	if r := reachIn(g, []string{"core"}); len(r.Nodes) != ReachMax || !r.More {
		t.Fatal(len(r.Nodes), r.More)
	}
}
