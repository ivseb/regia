package posture

import (
	"cmp"
	"slices"
	"strings"
)

// graph tiene le applicazioni e chi chiama chi.
type graph struct {
	apps  map[string]*ReachApp
	calls map[string][]string
}

var reachRank = map[string]int{ReachInternet: 4, ReachRestricted: 3, ReachInternal: 2, ReachIsolated: 1}

// widest è il più aperto dei due.
func widest(a, b string) string {
	if reachRank[b] > reachRank[a] {
		return b
	}
	return a
}

// assess dice se da Internet si può forzare l'applicazione e se chi ci arriva può andare oltre.
func (a *ReachApp) assess() {
	for _, p := range a.Problems {
		if a.Reach == ReachInternet && p.Open && !p.Shielded {
			a.breakable = true
		}
		a.passable = true
	}
}

// from dice quali applicazioni si raggiungono da un ingresso forzato. Quella che lui chiama si raggiunge sempre; per
// andare oltre, anche lei deve avere un problema grave.
func (g *graph) from(entry string) []string {
	seen := map[string]bool{entry: true}
	var out []string
	front := []string{entry}
	for step := 0; step < maxSteps && len(front) > 0; step++ {
		var next []string
		for _, id := range front {
			for _, to := range g.calls[id] {
				if seen[to] || g.apps[to] == nil {
					continue
				}
				seen[to] = true
				out = append(out, to)
				if g.apps[to].passable {
					next = append(next, to)
				}
			}
		}
		front = next
	}
	return out
}

// branch costruisce l'albero di un ingresso: ogni applicazione compare una volta sola, dove ci si arriva prima.
func (g *graph) branch(entry string) []ReachNode {
	parent := map[string]string{}
	seen := map[string]bool{entry: true}
	order := []string{entry}
	depth := map[string]int{entry: 0}
	for i := 0; i < len(order); i++ {
		id := order[i]
		if depth[id] == maxSteps || (id != entry && !g.apps[id].passable) {
			continue
		}
		for _, to := range g.calls[id] {
			if seen[to] || g.apps[to] == nil {
				continue
			}
			seen[to], parent[to], depth[to] = true, id, depth[id]+1
			order = append(order, to)
		}
	}
	children := map[string][]ReachNode{}
	for i := len(order) - 1; i > 0; i-- {
		id := order[i]
		n := ReachNode{ReachApp: *g.apps[id], Reached: children[id]}
		if n.Reached == nil {
			n.Reached = []ReachNode{}
		}
		slices.SortStableFunc(n.Reached, func(x, y ReachNode) int { return compareReach(x.ReachApp, y.ReachApp) })
		children[parent[id]] = append(children[parent[id]], n)
	}
	out := children[entry]
	if out == nil {
		out = []ReachNode{}
	}
	slices.SortStableFunc(out, func(x, y ReachNode) int { return compareReach(x.ReachApp, y.ReachApp) })
	return out
}

// judge dà a un'applicazione con un problema grave la sua priorità, e dice perché.
func (a *ReachApp) judge(reached bool) {
	if a.Grave == 0 {
		return
	}
	kev, live, inOpen, allShielded := false, false, false, true
	for _, p := range a.Problems {
		kev, live = kev || p.Kev, live || p.LiveSecret
		if p.Open {
			inOpen = true
			allShielded = allShielded && p.Shielded
		}
	}
	a.Priority, a.Why = a.exposed(reached, kev, inOpen && allShielded)
	if kev {
		a.Why = append(a.Why, WhyKev)
	}
	// Chi ha letto il codice può usare il segreto da dove vuole: non conta da dove si raggiunge l'applicazione.
	if live {
		a.Priority, a.Why = PriorityNow, append([]string{WhySecret}, a.Why...)
	}
	if a.Data {
		a.Why = append(a.Why, WhyData)
	} else if a.Application.Important {
		a.Why = append(a.Why, WhyImportant)
	}
}

// exposed dice quanto è urgente un problema grave secondo da dove ci si arriva. stopped: una protezione ferma tutto ciò
// che è aperto a Internet.
func (a *ReachApp) exposed(reached, kev, stopped bool) (string, []string) {
	switch {
	case a.breakable:
		return PriorityNow, []string{WhyOpen}
	case reached && (kev || a.Data || a.Application.Important):
		return PriorityNow, []string{WhyReached}
	case reached:
		return PrioritySoon, []string{WhyReached}
	case a.Reach == ReachInternet && stopped:
		return PrioritySoon, []string{WhyOpen, WhyShielded}
	case a.Reach == ReachInternet:
		return PrioritySoon, []string{WhyInside}
	case a.Reach == ReachRestricted:
		return PrioritySoon, []string{WhyRestricted}
	case a.Development && a.Reach == "":
		return PriorityPlanned, []string{WhyUnreleased}
	case a.Unknown || a.Reach == "":
		return PrioritySoon, []string{WhyUnknown}
	case kev && a.Reach == ReachInternal:
		return PrioritySoon, []string{a.Reach}
	}
	return PriorityPlanned, []string{a.Reach}
}

var priorityRank = map[string]int{PriorityNow: 0, PrioritySoon: 1, PriorityPlanned: 2, "": 3}

// compareReach mette prima ciò che è più urgente, poi ciò che scade prima, poi per nome.
func compareReach(x, y ReachApp) int {
	return cmp.Or(cmp.Compare(priorityRank[x.Priority], priorityRank[y.Priority]), compareDue(x.DueAt, y.DueAt),
		strings.Compare(strings.ToLower(x.Application.Title), strings.ToLower(y.Application.Title)))
}

// settle calcola percorsi e priorità di tutte le applicazioni. Restituisce da quali ingressi si arriva a ognuna.
func (g *graph) settle() map[string][]string {
	reachedFrom := map[string][]string{}
	entries := []string{}
	for id, a := range g.apps {
		a.assess()
		if a.breakable {
			entries = append(entries, id)
		}
	}
	slices.Sort(entries)
	for _, e := range entries {
		for _, to := range g.from(e) {
			reachedFrom[to] = append(reachedFrom[to], e)
		}
	}
	for id, a := range g.apps {
		for _, e := range reachedFrom[id] {
			a.Via = append(a.Via, g.apps[e].Application.Title)
		}
		slices.Sort(a.Via)
		a.judge(len(a.Via) > 0)
		a.trim()
	}
	return reachedFrom
}

// solve compone la mappa con le applicazioni che keep lascia passare.
func (g *graph) solve(keep func(*ReachApp) bool) ReachMap {
	m := ReachMap{Branches: []ReachBranch{}, Others: []ReachApp{}, Crossed: []ReachApp{}, Healthy: []ReachApp{}}
	reachedFrom := g.settle()
	// Ciò che sta già in un ramo mostrato non si ripete negli elenchi.
	inBranch := func(id string) bool {
		return slices.ContainsFunc(reachedFrom[id], func(e string) bool { return keep(g.apps[e]) })
	}
	for id, a := range g.apps {
		if !keep(a) {
			continue
		}
		m.count(a)
		switch {
		case a.breakable:
			m.Branches = append(m.Branches, g.grow(id, reachedFrom))
		case inBranch(id):
		case a.Grave > 0:
			m.Others = append(m.Others, *a)
		case len(a.Via) > 0:
			m.Crossed = append(m.Crossed, *a)
		case a.Reach == ReachInternet:
			m.Healthy = append(m.Healthy, *a)
		default:
			m.quiet = append(m.quiet, *a)
		}
	}
	// Prima ciò che si sta già usando per attaccare, poi l'ingresso che, corretto, chiude più strade.
	slices.SortFunc(m.Branches, func(x, y ReachBranch) int {
		return cmp.Or(cmp.Compare(kevRank(x), kevRank(y)), cmp.Compare(y.Frees, x.Frees), compareReach(x.ReachApp, y.ReachApp))
	})
	slices.SortFunc(m.Others, compareReach)
	slices.SortFunc(m.Crossed, compareReach)
	slices.SortFunc(m.Healthy, compareReach)
	return m
}

func kevRank(b ReachBranch) int {
	if slices.Contains(b.Why, WhyKev) {
		return 0
	}
	return 1
}

func (m *ReachMap) count(a *ReachApp) {
	switch a.Priority {
	case PriorityNow:
		m.Counts.Now++
	case PrioritySoon:
		m.Counts.Soon++
	case PriorityPlanned:
		m.Counts.Planned++
	}
	if a.Reach == ReachInternet {
		m.Counts.Open++
	}
	if a.Unknown {
		m.Counts.Unknown++
	}
	if len(a.Via) > 0 {
		m.Counts.Reached++
	}
}

// grow compone il ramo di un ingresso e conta quante applicazioni si raggiungono solo da lì.
func (g *graph) grow(entry string, reachedFrom map[string][]string) ReachBranch {
	b := ReachBranch{ReachApp: *g.apps[entry], Reached: g.branch(entry)}
	for id, from := range reachedFrom {
		if !slices.Contains(from, entry) {
			continue
		}
		b.Total++
		if len(from) == 1 && !g.apps[id].breakable {
			b.Frees++
		}
	}
	return b
}
