package posture

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/modules/devsecops/vulns"
)

// Applications elenca le applicazioni con da dove si raggiungono, che cosa correggere ed entro quando, e come stanno in
// ogni ambiente. È la base della mappa, dell'elenco e della scheda: i numeri si calcolano qui una volta sola.
func (s *Service) Applications(ctx context.Context, tx pgx.Tx, actor engine.Actor, f Filter) (*Fleet, error) {
	shown, err := s.load(ctx, tx, actor, f)
	if err != nil {
		return nil, err
	}
	g, err := s.wholeGraph(ctx, tx, actor, f, shown)
	if err != nil {
		return nil, err
	}
	q, now := posturesql.New(tx), s.NowUTC()
	if err := g.asked(ctx, q, shown, now); err != nil {
		return nil, err
	}
	g.settle()
	out := &Fleet{At: now, Items: make([]FleetApp, 0, len(shown)), Secures: secures(actor), Acts: vulns.CanAct(actor)}
	for _, a := range shown {
		r := *g.apps[a.ID]
		if !canReadAll(actor) {
			r.Via = []string{}
		}
		out.Items = append(out.Items, r.fleet(now, len(g.apps[a.ID].Via) > 0))
	}
	if err := out.places(ctx, q, newScope(shown).ids); err != nil {
		return nil, err
	}
	slices.SortStableFunc(out.Items, func(x, y FleetApp) int { return compareReach(x.ReachApp, y.ReachApp) })
	return out, nil
}

// fleet dice dove sta l'applicazione sulla mappa e quando va fatto il suo lavoro.
func (a ReachApp) fleet(now time.Time, reached bool) FleetApp {
	return FleetApp{ReachApp: a, Zone: a.zone(reached), When: a.when(now), Assets: []AssetRef{}, Places: []Place{},
		Criticality: a.Application.criticality, CheckedAt: a.checkedAt, BuiltAt: a.builtAt, Services: a.services}
}

func (a *ReachApp) zone(reached bool) string {
	switch {
	case a.Reach == ReachInternet:
		return ZoneInternet
	case reached:
		return ZoneReached
	case a.Reach == ReachRestricted:
		return ZoneRestricted
	case a.Development:
		return ZoneDevelopment
	case a.Unknown || a.Reach == "":
		return ZoneUnknown
	}
	return ZoneInternal
}

func (a *ReachApp) when(now time.Time) string {
	switch {
	case a.Grave == 0 && a.checkedAt == nil:
		return WhenNever
	case a.Grave == 0:
		return WhenFine
	case a.Development && a.Reach != ReachInternet:
		return WhenBefore
	case a.DueAt == nil:
		return WhenLater
	case a.DueAt.Before(now):
		return WhenLate
	case a.DueAt.Before(now.AddDate(0, 0, weekDays)):
		return WhenWeek
	case a.DueAt.Before(now.AddDate(0, 0, monthDays)):
		return WhenMonth
	}
	return WhenLater
}

// places aggiunge gli ambienti e gli asset logici.
func (f *Fleet) places(ctx context.Context, q *posturesql.Queries, ids []string) error {
	at := make(map[string]*FleetApp, len(f.Items))
	for i := range f.Items {
		at[f.Items[i].Application.ID] = &f.Items[i]
	}
	running, err := q.RunningVersions(ctx, ids)
	if err != nil {
		return err
	}
	f.Environments = []string{}
	for _, r := range running {
		a := at[r.ApplicationID]
		p := Place{Name: r.Environment, Production: r.IsProduction, Versions: r.Versions, Services: int(r.Services), Unchecked: int(r.Services - r.Checked), State: StateFine}
		p.Grave = a.running[r.Environment]
		if p.Grave > 0 {
			p.State = StateGrave
		} else if p.Unchecked > 0 {
			p.State = StateUnchecked
		}
		a.Places = append(a.Places, p)
	}
	slices.SortStableFunc(running, func(x, y posturesql.RunningVersionsRow) int {
		return cmp.Or(-compareBool(x.IsProduction, y.IsProduction), cmp.Compare(y.Ordinal, x.Ordinal), strings.Compare(x.Environment, y.Environment))
	})
	for _, r := range running {
		f.Environments = addOnce(f.Environments, r.Environment)
	}
	assets, err := q.ApplicationAssets(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range assets {
		a := at[r.ApplicationID]
		a.Assets = append(a.Assets, AssetRef{ID: r.ID, Key: r.Key, Title: r.Title})
	}
	return nil
}

func compareBool(x, y bool) int {
	switch {
	case x == y:
		return 0
	case x:
		return 1
	}
	return -1
}

// everywhere completa le applicazioni con ciò che si sa fuori dalla produzione: in quali ambienti gira ogni problema,
// quelli che girano ancora solo altrove, e se l'applicazione è in lavorazione.
func (g *graph) everywhere(ctx context.Context, q *posturesql.Queries, ids []string) error {
	running, err := q.ProblemsRunning(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range running {
		g.apps[r.ApplicationID].runs(r)
	}
	signals, err := q.PipelineSignals(ctx, ids)
	if err != nil {
		return err
	}
	for _, r := range signals {
		a := g.apps[r.ApplicationID]
		a.services, a.checkedAt, a.builtAt = int(r.Services), moment(r.CheckedAt), moment(r.BuiltAt)
		a.seen = a.checkedAt != nil || a.builtAt != nil || r.WorkedAt.Valid
	}
	for _, a := range g.apps {
		a.Development = !a.production && (a.Application.planned || (a.seen && !a.Application.operating))
	}
	return nil
}

// runs dice dove gira un problema. Se in produzione è già chiuso ma altrove c'è ancora, conta lo stesso: senza la
// scadenza, che valeva per la produzione.
func (a *ReachApp) runs(r posturesql.ProblemsRunningRow) {
	if a.running == nil {
		a.running = map[string]int{}
	}
	for _, e := range r.Environments {
		a.running[e]++
	}
	for i := range a.Problems {
		if a.Problems[i].CVE == r.Cve {
			a.Problems[i].Where, a.Problems[i].Loose = r.Environments, r.Loose
			return
		}
	}
	if !r.Closed {
		return
	}
	a.Problems = append(a.Problems, ReachProblem{CVE: r.Cve, Package: r.Package, Summary: r.Summary, FixedIn: r.FixedIn, Kev: r.Kev, Open: r.Internet, Where: r.Environments, Loose: r.Loose})
	a.Grave++
}

// fixesOf raccoglie i problemi per aggiornamento: chi corregge aggiorna un pacchetto, non una vulnerabilità per volta.
func fixesOf(problems []ReachProblem) []Fix {
	out, at := []Fix{}, map[string]int{}
	stuck := map[string]bool{}
	for _, p := range problems {
		key := p.Package
		if key == "" {
			key = "\x00" + p.CVE
		}
		i, ok := at[key]
		if !ok {
			i = len(out)
			at[key] = i
			out = append(out, Fix{Package: p.Package, Problem: p.CVE, Text: cmp.Or(p.Summary, p.CVE), Where: []string{}, Loose: true})
		}
		f := &out[i]
		f.Closes++
		f.Kev, f.LiveSecret = f.Kev || p.Kev, f.LiveSecret || p.LiveSecret
		f.Loose = f.Loose && p.Loose
		f.Where = addOnce(f.Where, p.Where...)
		switch {
		case p.FixedIn == "":
			stuck[key] = true
			f.To = ""
		case !stuck[key] && (f.To == "" || core.CompareVersions(p.FixedIn, f.To) > 0):
			f.To = p.FixedIn
		}
	}
	return out
}
