package posture

import (
	"slices"
	"testing"
	"time"

	"regia/internal/modules/devsecops/internal/posturesql"
)

func TestZoneAndWhen(t *testing.T) {
	now := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	in := func(days int) *time.Time { d := now.AddDate(0, 0, days); return &d }
	cases := []struct {
		name       string
		app        ReachApp
		reached    bool
		zone, when string
	}{
		{"aperta e in ritardo", ReachApp{Reach: ReachInternet, Grave: 1, DueAt: in(-1)}, true, ZoneInternet, WhenLate},
		{"interna ma raggiunta", ReachApp{Reach: ReachInternal, Grave: 1, DueAt: in(3)}, true, ZoneReached, WhenWeek},
		{"solo con un accesso", ReachApp{Reach: ReachRestricted, Grave: 1, DueAt: in(20)}, false, ZoneRestricted, WhenMonth},
		{"interna, con calma", ReachApp{Reach: ReachInternal, Grave: 1, DueAt: in(90)}, false, ZoneInternal, WhenLater},
		{"problema senza scadenza", ReachApp{Reach: ReachInternal, Grave: 1}, false, ZoneInternal, WhenLater},
		{"non pubblicata, con un problema", ReachApp{Development: true, Grave: 1, DueAt: in(-5)}, false, ZoneDevelopment, WhenBefore},
		{"in lavorazione ma già aperta", ReachApp{Development: true, Reach: ReachInternet, Grave: 1, DueAt: in(-5)}, false, ZoneInternet, WhenLate},
		{"mai controllata", ReachApp{Unknown: true}, false, ZoneUnknown, WhenNever},
		{"controllata e pulita", ReachApp{Reach: ReachInternal, checkedAt: in(-2)}, false, ZoneInternal, WhenFine},
	}
	for _, c := range cases {
		if a := c.app.fleet(now, c.reached); a.Zone != c.zone || a.When != c.when {
			t.Errorf("%s: %q e %q, attese %q e %q", c.name, a.Zone, a.When, c.zone, c.when)
		}
	}
}

func TestFixesGroupProblemsByUpdate(t *testing.T) {
	got := fixesOf([]ReachProblem{
		{CVE: "CVE-1", Package: "openssl", FixedIn: "3.0.9", Where: []string{"prod"}},
		{CVE: "CVE-2", Package: "openssl", FixedIn: "3.0.14", Where: []string{"collaudo", "prod"}, Kev: true},
		{CVE: "CVE-3", Package: "log4j", FixedIn: "2.17.1"},
		{CVE: "CVE-4", Package: "log4j"},
		{CVE: "regola-1", Summary: "Password nel codice", Loose: true},
	})
	if len(got) != 3 {
		t.Fatalf("correzioni %+v, attese tre", got)
	}
	if f := got[0]; f.To != "3.0.14" || f.Closes != 2 || !f.Kev || !slices.Equal(f.Where, []string{"prod", "collaudo"}) || f.Loose {
		t.Errorf("un solo aggiornamento, alla versione che chiude tutto: %+v", f)
	}
	if got[1].To != "" {
		t.Errorf("se per un problema la correzione non c'è, non si promette una versione: %+v", got[1])
	}
	if got[2].Package != "" || got[2].Text != "Password nel codice" || !got[2].Loose {
		t.Errorf("nel codice non c'è un pacchetto da aggiornare: %+v", got[2])
	}
}

func TestProblemClosedInProductionStillRunsElsewhere(t *testing.T) {
	a := &ReachApp{Problems: []ReachProblem{{CVE: "CVE-1"}}, Grave: 1}
	a.runs(posturesql.ProblemsRunningRow{Cve: "CVE-1", Environments: []string{"prod"}})
	a.runs(posturesql.ProblemsRunningRow{Cve: "CVE-2", Environments: []string{"collaudo"}, Closed: true})
	// Aperto ma escluso da chi ha deciso: non torna fra i problemi solo perché gira.
	a.runs(posturesql.ProblemsRunningRow{Cve: "CVE-3", Environments: []string{"prova"}})
	if a.Grave != 2 || len(a.Problems) != 2 || a.Problems[1].CVE != "CVE-2" || a.Problems[1].DueAt != nil {
		t.Errorf("problemi %+v: attesi quello di produzione e quello rimasto in collaudo", a.Problems)
	}
	if !slices.Equal(a.Problems[0].Where, []string{"prod"}) {
		t.Errorf("non dice dove gira: %+v", a.Problems[0])
	}
}
