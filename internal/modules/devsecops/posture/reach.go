package posture

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/platform/sqlval"
)

// ReachableFromInternet compone la mappa di ciò che si raggiunge da Internet. I percorsi si calcolano su tutte le
// applicazioni che chi guarda può vedere; il filtro sceglie solo quali mostrare. Chi risponde di un'applicazione vede
// le sue e perché contano, senza i nomi di quelle altrui da cui ci si arriva.
func (s *Service) ReachableFromInternet(ctx context.Context, tx pgx.Tx, actor engine.Actor, f Filter, platform string) (*ReachMap, error) {
	shown, err := s.load(ctx, tx, actor, f)
	if err != nil {
		return nil, err
	}
	g, err := s.wholeGraph(ctx, tx, actor, f, shown)
	if err != nil {
		return nil, err
	}
	visible := make(map[string]bool, len(shown))
	for _, a := range shown {
		visible[a.ID] = f.keep(a)
	}
	if err := g.asked(ctx, posturesql.New(tx), shown, s.NowUTC()); err != nil {
		return nil, err
	}
	m := g.solve(func(a *ReachApp) bool {
		return visible[a.Application.ID] && (platform == "" || slices.Contains(a.Platforms, platform))
	})
	m.At, m.Secures = s.NowUTC(), secures(actor)
	m.AreaOptions, m.SupplierOptions = options(shown)
	m.Platforms = platformNames(g, visible)
	if !canReadAll(actor) {
		m.hideOthers(visible)
	}
	return &m, nil
}

// wholeGraph carica i percorsi fra tutte le applicazioni, anche quando il filtro ne ha lette solo alcune: a una propria
// applicazione si può arrivare passando da quella di un altro team.
func (s *Service) wholeGraph(ctx context.Context, tx pgx.Tx, actor engine.Actor, f Filter, shown []Application) (*graph, error) {
	apps := shown
	if f.Mine || f.Application != "" {
		var err error
		if apps, err = s.fetch(ctx, tx, posturesql.ApplicationsParams{}, actor); err != nil {
			return nil, err
		}
	}
	return loadGraph(ctx, posturesql.New(tx), apps)
}

// asked aggiunge le richieste già fatte a chi risponde delle applicazioni mostrate.
func (g *graph) asked(ctx context.Context, q *posturesql.Queries, shown []Application, now time.Time) error {
	byKey, err := loadAsks(ctx, q, newScope(shown).ids, now)
	if err != nil {
		return err
	}
	for _, a := range shown {
		if n := g.apps[a.ID]; n != nil {
			n.Ask = byKey[askKey{AskReach, a.ID}]
		}
	}
	return nil
}

func platformNames(g *graph, visible map[string]bool) []string {
	out := []string{}
	for id, a := range g.apps {
		if visible[id] {
			out = append(out, a.Platforms...)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// hideOthers toglie ciò che riguarda applicazioni di cui chi guarda non risponde: resta che ci si arriva, non da dove.
func (m *ReachMap) hideOthers(mine map[string]bool) {
	for i := range m.Branches {
		b := &m.Branches[i]
		b.Reached, b.Via = own(b.Reached, mine), []string{}
	}
	for _, list := range [][]ReachApp{m.Others, m.Crossed, m.Healthy, m.quiet} {
		for i := range list {
			list[i].Via = []string{}
		}
	}
}

func own(nodes []ReachNode, mine map[string]bool) []ReachNode {
	out := []ReachNode{}
	for _, n := range nodes {
		n.Via, n.Reached = []string{}, own(n.Reached, mine)
		if mine[n.Application.ID] {
			out = append(out, n)
		} else {
			out = append(out, n.Reached...)
		}
	}
	return out
}

// loadGraph legge installazioni, problemi gravi e dipendenze delle applicazioni.
func loadGraph(ctx context.Context, q *posturesql.Queries, apps []Application) (*graph, error) {
	g := &graph{apps: make(map[string]*ReachApp, len(apps)), calls: map[string][]string{}}
	ids := make([]string, 0, len(apps))
	for _, a := range apps {
		ids = append(ids, a.ID)
		g.apps[a.ID] = &ReachApp{Application: a, Data: a.valuable, Environments: []string{}, Platforms: []string{}, Protections: []string{},
			Idle: []string{}, Why: []string{}, Problems: []ReachProblem{}, Via: []string{}, Fixes: []Fix{}}
	}
	installs, err := q.ReachInstallations(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range installs {
		g.apps[r.ApplicationID].install(r)
	}
	problems, err := q.ReachProblems(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range problems {
		g.apps[sqlval.Deref(r.ApplicationID)].problem(r)
	}
	if err := g.everywhere(ctx, q, ids); err != nil {
		return nil, err
	}
	edges, err := q.ReachEdges(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, e := range edges {
		g.calls[e.SourceID] = append(g.calls[e.SourceID], e.TargetID)
	}
	return g, nil
}

func addOnce(list []string, more ...string) []string {
	for _, v := range more {
		if v != "" && !slices.Contains(list, v) {
			list = append(list, v)
		}
	}
	return list
}

func (a *ReachApp) install(r posturesql.ReachInstallationsRow) {
	a.Reach = widest(a.Reach, r.Exposure)
	a.Unknown = a.Unknown || (r.Exposure == "" && r.IsProduction)
	a.Platforms = addOnce(a.Platforms, r.Platform)
	a.production = a.production || r.IsProduction
	if r.Exposure == ReachInternet {
		a.Environments = addOnce(a.Environments, r.Environment)
	}
	// Le protezioni si leggono dove servono: davanti a ciò che si raggiunge da fuori.
	if r.Exposure == ReachInternet || r.Exposure == ReachRestricted {
		a.Protections, a.Idle = addOnce(a.Protections, r.Protections...), addOnce(a.Idle, r.Idle...)
	}
}

func (a *ReachApp) problem(r posturesql.ReachProblemsRow) {
	p := ReachProblem{CVE: sqlval.Deref(r.Cve), Package: sqlval.Deref(r.Package), Summary: sqlval.Deref(r.Summary), FixedIn: sqlval.Deref(r.FixedIn),
		Kev: yes(r.Kev), Open: yes(r.Open), Shielded: yes(r.Shielded), DueAt: r.DueAt, LiveSecret: yes(r.LiveSecret), Where: []string{}}
	a.Problems = append(a.Problems, p)
	a.Grave++
	if p.DueAt != nil && (a.DueAt == nil || p.DueAt.Before(*a.DueAt)) {
		a.DueAt = p.DueAt
	}
}

func yes(b *bool) bool { return b != nil && *b }

// trim accorcia gli elenchi dei problemi per la risposta: prima quelli aperti a Internet e non fermati.
func (a *ReachApp) trim() {
	slices.SortStableFunc(a.Problems, func(x, y ReachProblem) int {
		return problemRank(x) - problemRank(y)
	})
	a.Fixes = fixesOf(a.Problems)
	if len(a.Problems) > maxProblems {
		a.Problems = a.Problems[:maxProblems]
	}
}

func problemRank(p ReachProblem) int {
	r := 3
	if p.Kev || p.LiveSecret {
		r--
	}
	if p.Open && !p.Shielded {
		r -= 2
	}
	return r
}

// ReachOf dice perché un'applicazione conta quanto conta, in parole: serve a chiedere un consiglio.
func (s *Service) ReachOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, application string) (*ReachApp, []string, error) {
	mine := !canReadAll(actor)
	m, err := s.ReachableFromInternet(ctx, tx, actor, Filter{Application: strings.TrimSpace(application), Everything: true, Mine: mine}, "")
	if err != nil {
		return nil, nil, err
	}
	for _, b := range m.Branches {
		return &b.ReachApp, titles(b.Reached), nil
	}
	for _, list := range [][]ReachApp{m.Others, m.Crossed, m.Healthy, m.quiet} {
		if len(list) > 0 {
			return &list[0], nil, nil
		}
	}
	return nil, nil, engine.ErrNotFound
}

func titles(nodes []ReachNode) []string {
	var out []string
	for _, n := range nodes {
		out = append(append(out, n.Application.Title), titles(n.Reached)...)
	}
	return out
}
