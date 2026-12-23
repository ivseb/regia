package posture

import (
	"slices"
	"testing"
)

// net costruisce un piccolo parco: chi chiama chi, e come sta ognuno.
func net(apps map[string]ReachApp, calls map[string][]string) *graph {
	g := &graph{apps: map[string]*ReachApp{}, calls: calls}
	for id, a := range apps {
		a.Application.ID, a.Application.Title, a.Grave = id, id, len(a.Problems)
		g.apps[id] = &a
	}
	return g
}

func all(*ReachApp) bool { return true }

var (
	grave    = []ReachProblem{{CVE: "CVE-1", Open: true}}
	inner    = []ReachProblem{{CVE: "CVE-1"}}
	kev      = []ReachProblem{{CVE: "CVE-1", Open: true, Kev: true}}
	kevInner = []ReachProblem{{CVE: "CVE-1", Kev: true}}
	stopped  = []ReachProblem{{CVE: "CVE-1", Open: true, Shielded: true}}
)

func TestPriorityDependsOnWhoCanReachIt(t *testing.T) {
	cases := []struct {
		name string
		app  ReachApp
		via  bool
		want string
		why  string
	}{
		{"aperta e senza protezione", ReachApp{Reach: ReachInternet, Problems: grave}, false, PriorityNow, WhyOpen},
		{"aperta, protezione che vale", ReachApp{Reach: ReachInternet, Problems: stopped}, false, PrioritySoon, WhyShielded},
		{"aperta, ma il problema sta dentro", ReachApp{Reach: ReachInternet, Problems: inner}, false, PrioritySoon, WhyInside},
		{"già usato in attacchi e aperta", ReachApp{Reach: ReachInternet, Problems: kev}, false, PriorityNow, WhyKev},
		{"interna, dati di persone, raggiunta", ReachApp{Reach: ReachInternal, Problems: inner, Data: true}, true, PriorityNow, WhyReached},
		{"interna, niente di prezioso, raggiunta", ReachApp{Reach: ReachInternal, Problems: inner}, true, PrioritySoon, WhyReached},
		{"interna e basta", ReachApp{Reach: ReachInternal, Problems: inner, Data: true}, false, PriorityPlanned, WhyInternal},
		{"interna, già usato in attacchi", ReachApp{Reach: ReachInternal, Problems: kevInner}, false, PrioritySoon, WhyKev},
		{"isolata, già usato in attacchi", ReachApp{Reach: ReachIsolated, Problems: kevInner}, false, PriorityPlanned, WhyIsolated},
		{"solo con VPN", ReachApp{Reach: ReachRestricted, Problems: inner}, false, PrioritySoon, WhyRestricted},
		{"non si sa", ReachApp{Unknown: true, Problems: inner}, false, PrioritySoon, WhyUnknown},
		{"nessun problema grave", ReachApp{Reach: ReachInternet}, false, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := c.app
			a.Grave = len(a.Problems)
			a.assess()
			a.judge(c.via)
			if a.Priority != c.want || (c.why != "" && !slices.Contains(a.Why, c.why)) {
				t.Errorf("priorità %q perché %v, attesa %q per %q", a.Priority, a.Why, c.want, c.why)
			}
		})
	}
}

func TestPathsStopWhereNothingCanBeBroken(t *testing.T) {
	g := net(map[string]ReachApp{
		"portale":  {Reach: ReachInternet, Problems: grave},
		"polizze":  {Reach: ReachInternal, Problems: inner, Data: true},
		"archivio": {Reach: ReachInternal},
		"stampe":   {Reach: ReachInternal},
		"dietro":   {Reach: ReachInternal},
		"sito":     {Reach: ReachInternet},
		"blog":     {Reach: ReachInternal},
	}, map[string][]string{
		"portale": {"polizze", "stampe"}, "polizze": {"archivio", "portale"},
		"stampe": {"dietro"}, // stampe è sana: da lì non si va oltre
		"sito":   {"blog"},   // il sito è sano: non è un ingresso
	})
	m := g.solve(all)
	if len(m.Branches) != 1 || m.Branches[0].Application.ID != "portale" {
		t.Fatalf("rami %+v, atteso il solo portale", m.Branches)
	}
	b := m.Branches[0]
	if b.Total != 3 || b.Frees != 3 {
		t.Errorf("raggiunte %d e liberate %d, attese 3 e 3", b.Total, b.Frees)
	}
	if len(b.Reached) != 2 || b.Reached[0].Application.ID != "polizze" || len(b.Reached[0].Reached) != 1 {
		t.Errorf("sotto il portale: %+v; attese prima polizze (con archivio), poi stampe", b.Reached)
	}
	for _, id := range []string{"dietro", "blog"} {
		if len(g.apps[id].Via) > 0 {
			t.Errorf("%s risulta raggiungibile da %v", id, g.apps[id].Via)
		}
	}
	if len(m.Healthy) != 1 || m.Counts.Open != 2 || m.Counts.Reached != 3 {
		t.Errorf("sane %d, conteggi %+v", len(m.Healthy), m.Counts)
	}
}

func TestBranchThatFreesMoreComesFirst(t *testing.T) {
	apps := map[string]ReachApp{"uno": {Reach: ReachInternet, Problems: grave}, "due": {Reach: ReachInternet, Problems: grave},
		"a": {Reach: ReachInternal}, "b": {Reach: ReachInternal}, "c": {Reach: ReachInternal}}
	calls := map[string][]string{"uno": {"a"}, "due": {"a", "b", "c"}}
	m := net(apps, calls).solve(all)
	if m.Branches[0].Application.ID != "due" || m.Branches[0].Frees != 2 || m.Branches[1].Frees != 0 {
		t.Errorf("ordine %s (%d), %s (%d): atteso due (2), uno (0)", m.Branches[0].Application.ID, m.Branches[0].Frees, m.Branches[1].Application.ID, m.Branches[1].Frees)
	}
	// Un problema già usato in attacchi passa davanti a tutto.
	apps["uno"] = ReachApp{Reach: ReachInternet, Problems: kev}
	if m = net(apps, calls).solve(all); m.Branches[0].Application.ID != "uno" {
		t.Error("prima viene ciò che si sta già usando per attaccare")
	}
}

func TestOwnersSeeTheirsWithoutOtherNames(t *testing.T) {
	g := net(map[string]ReachApp{"altrui": {Reach: ReachInternet, Problems: grave}, "mia": {Reach: ReachInternal, Problems: inner}, "sana": {Reach: ReachInternal}},
		map[string][]string{"altrui": {"mia", "sana"}})
	mine := map[string]bool{"mia": true, "sana": true}
	m := g.solve(func(a *ReachApp) bool { return mine[a.Application.ID] })
	m.hideOthers(mine)
	if len(m.Branches) != 0 || len(m.Others) != 1 || len(m.Crossed) != 1 {
		t.Fatalf("mappa %+v: attese una con un problema e una attraversata", m)
	}
	if len(m.Others[0].Via) != 0 || !slices.Contains(m.Others[0].Why, WhyReached) {
		t.Errorf("deve sapere che ci si arriva (%v) ma non da dove (%v)", m.Others[0].Why, m.Others[0].Via)
	}
}
