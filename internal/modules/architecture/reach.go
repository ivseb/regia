package architecture

import (
	"context"
	"errors"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

const (
	// ReachDepth: oltre questa distanza un cambiamento si perde, e l'elenco non aiuta più nessuno.
	ReachDepth = 5
	// ReachMax è quante applicazioni si guardano per un solo lavoro.
	ReachMax = 20
)

// ErrReachStart: nessuna delle applicazioni di partenza esiste, o chi chiede non le può vedere.
var ErrReachStart = errors.New("nessuna applicazione di partenza")

// ReachNode è un elemento a cui può arrivare un cambiamento. Level è la distanza dalla partenza, zero per le
// applicazioni di partenza; From è l'elemento da cui ci si arriva e Via il collegamento con quello.
type ReachNode struct {
	Node
	Level int    `json:"level"`
	From  string `json:"from,omitempty"`
	Via   string `json:"via,omitempty"`
	// Needed: non dipende dalla partenza, è la partenza che dipende da lui.
	Needed bool `json:"needed,omitempty"`
}

// ReachLink è un collegamento scritto in Architettura fra due elementi raggiunti; Name è il suo nome per esteso.
type ReachLink struct {
	Edge
	Name string `json:"name"`
}

// Reach è fin dove arriva un cambiamento. Hidden conta gli elementi che chi chiede non può vedere; More dice che
// oltre il limite ce ne sono altri.
type Reach struct {
	Nodes  []ReachNode `json:"nodes"`
	Links  []ReachLink `json:"links"`
	Hidden int         `json:"hidden"`
	More   bool        `json:"more"`
}

// Reach segue le dipendenze dalle applicazioni indicate: tutto ciò che ne dipende, a catena, e ciò di cui hanno
// bisogno direttamente. Chi non può vedere un elemento non ne riceve il nome, ma sa che la strada passa di lì.
func (s *Service) Reach(ctx context.Context, tx pgx.Tx, actor engine.Actor, starts []string) (*Reach, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	g, err := loadGraph(ctx, tx, nil)
	if err != nil {
		return nil, err
	}
	onlyDependencies(g)
	r := reachIn(g, starts)
	ids := make([]string, len(r.Nodes))
	for i, n := range r.Nodes {
		ids[i] = n.ID
	}
	seen, err := s.eng.VisibleElementIDs(ctx, tx, actor, ids)
	if err != nil {
		return nil, err
	}
	r.hide(seen)
	if len(r.Nodes) == 0 || r.Nodes[0].Level > 0 {
		return nil, ErrReachStart
	}
	return r, nil
}

// Find riconosce un elemento da identificativo, chiave, codice o nome; vuoto se non esiste, se il nome è di più d'uno o
// se chi chiede non lo può vedere.
func (s *Service) Find(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (string, error) {
	n, err := resolveNode(ctx, tx, ref, nil)
	if n == nil || err != nil {
		return "", ignoreAmbiguous(err)
	}
	seen, err := s.eng.VisibleElementIDs(ctx, tx, actor, []string{n.ID})
	if err != nil || len(seen) == 0 {
		return "", err
	}
	return n.ID, nil
}

// onlyDependencies toglie dal grafo le capability e i collegamenti che non sono dipendenze: un cambiamento non passa
// da lì.
func onlyDependencies(g *Graph) {
	dep := map[string]bool{}
	for _, t := range g.EdgeTypes {
		dep[t.Key] = t.Category == catDependency
	}
	g.Nodes = slices.DeleteFunc(g.Nodes, func(n Node) bool { return n.Type == CapabilityType || n.StateCategory == "cancelled" })
	in := map[string]bool{}
	for _, n := range g.Nodes {
		in[n.ID] = true
	}
	g.Edges = slices.DeleteFunc(g.Edges, func(e Edge) bool { return !dep[e.Type] || !in[e.Source] || !in[e.Target] })
}

func reachIn(g *Graph, starts []string) *Reach {
	r := &Reach{Nodes: []ReachNode{}, Links: []ReachLink{}}
	byID := map[string]Node{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}
	found := map[string]bool{}
	add := func(n ReachNode) {
		node, ok := byID[n.ID]
		if !ok || found[n.ID] {
			return
		}
		if len(r.Nodes) == ReachMax {
			r.More = true
			return
		}
		found[n.ID] = true
		n.Node = node
		r.Nodes = append(r.Nodes, n)
	}
	for _, id := range starts {
		add(ReachNode{Node: Node{ID: id}})
	}
	first := len(r.Nodes)
	dependents, dependencies := dependencyMaps(g)
	for i := 0; i < len(r.Nodes); i++ {
		n := r.Nodes[i]
		if n.Level == ReachDepth {
			break
		}
		for _, e := range dependents[n.ID] {
			add(ReachNode{Node: Node{ID: e.to}, Level: n.Level + 1, From: n.ID, Via: e.rel})
		}
	}
	for _, n := range r.Nodes[:first] {
		for _, e := range dependencies[n.ID] {
			add(ReachNode{Node: Node{ID: e.to}, Level: 1, From: n.ID, Via: e.rel, Needed: true})
		}
	}
	names := map[string]string{}
	for _, t := range g.EdgeTypes {
		names[t.Key] = t.OutwardName
	}
	for _, e := range g.Edges {
		if found[e.Source] && found[e.Target] {
			r.Links = append(r.Links, ReachLink{Edge: e, Name: names[e.Type]})
		}
	}
	return r
}

// hide tiene solo gli elementi visibili; chi veniva da uno nascosto resta, senza dire da dove.
func (r *Reach) hide(seen []string) {
	ok := map[string]bool{}
	for _, id := range seen {
		ok[id] = true
	}
	before := len(r.Nodes)
	r.Nodes = slices.DeleteFunc(r.Nodes, func(n ReachNode) bool { return !ok[n.ID] })
	r.Hidden = before - len(r.Nodes)
	for i := range r.Nodes {
		if from := r.Nodes[i].From; from != "" && !ok[from] {
			r.Nodes[i].From, r.Nodes[i].Via = "", ""
		}
	}
	r.Links = slices.DeleteFunc(r.Links, func(l ReachLink) bool { return !ok[l.Source] || !ok[l.Target] })
}

// ignoreAmbiguous: un nome che indica più elementi non ne indica nessuno.
func ignoreAmbiguous(err error) error {
	var unclear *engine.ValidationError
	if errors.As(err, &unclear) {
		return nil
	}
	return err
}
