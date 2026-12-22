package architecture

// Grafo dell'architettura e analisi d'impatto. I nodi sono
// gli elementi dei tipi indicati nelle impostazioni (applicazioni, asset logici,
// capability, fornitori ICT...); gli archi sono le relazioni dei tipi dell'architettura
// tra due nodi, più la gerarchia delle capability. Il browser riceve il grafo intero
// (centinaia o poche migliaia di nodi) e filtra e disegna da sé.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/sqlval"
)

// Node è un elemento del grafo del catalogo, con criticità, classificazione TIME, team e la più vicina data di fine supporto delle sue tecnologie.
type Node struct {
	ID            string  `json:"id"`
	Key           string  `json:"key"`
	Name          string  `json:"name"`
	Type          string  `json:"type"`
	TypeName      string  `json:"type_name"`
	State         string  `json:"state"`
	StateCategory string  `json:"state_category"`
	Code          *string `json:"code,omitempty"`
	Criticality   *string `json:"criticality,omitempty"`
	DORA          bool    `json:"dora,omitempty"`
	Time          *string `json:"time,omitempty"`
	TeamID        *string `json:"team_id,omitempty"`
	Team          *string `json:"team,omitempty"`
	ParentID      *string `json:"parent_id,omitempty"`
	// EndOfSupport: la data di fine supporto più vicina tra le tecnologie dell'applicazione.
	EndOfSupport *string `json:"end_of_support,omitempty"`
}

// Edge è una relazione del grafo, dall'origine alla destinazione secondo il verso del suo tipo.
type Edge struct {
	ID     string         `json:"id"`
	Type   string         `json:"type"`
	Source string         `json:"source"`
	Target string         `json:"target"`
	Attrs  map[string]any `json:"attrs,omitempty"`
}

// EdgeType è un tipo di relazione presente nel grafo, con i due nomi e la direzione dell'impatto (forward, reverse, none).
type EdgeType struct {
	Key             string `json:"key"`
	OutwardName     string `json:"outward_name"`
	InwardName      string `json:"inward_name"`
	Category        string `json:"category"`
	ImpactDirection string `json:"impact_direction"`
}

// Graph è il grafo del catalogo: elementi, relazioni e le tabelle di tipi e team per filtrarlo.
type Graph struct {
	Nodes     []Node     `json:"nodes"`
	Edges     []Edge     `json:"edges"`
	EdgeTypes []EdgeType `json:"edge_types"`
	NodeTypes []NamedKey `json:"node_types"`
	Teams     []NamedKey `json:"teams"`
}

// NamedKey è una voce chiave–nome dei filtri del grafo.
type NamedKey struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// relHierarchy è l'arco sintetico tra una capability e la sua capability padre.
const relHierarchy = "_parent"

// nodesFromRows porta le righe delle due letture dei nodi (tutti o per identificativo) ai nodi del grafo.
func nodesFromRows[R archsql.GraphNodesRow | archsql.GraphNodesByIDsRow](rows []R) []Node {
	out := make([]Node, len(rows))
	for i, raw := range rows {
		r := archsql.GraphNodesRow(raw)
		out[i] = Node{ID: r.ID, Key: r.Ref, Name: r.Title, Type: r.TypeKey, TypeName: r.TypeName, State: r.State, StateCategory: r.StateCategory,
			Code: r.Code, Criticality: r.Criticality, DORA: r.Dora, Time: r.TimeRating, TeamID: r.TeamID, Team: r.Team, ParentID: r.ParentID,
			EndOfSupport: r.EndOfSupport}
	}
	return out
}

// loadGraph carica nodi e archi; ids non vuoto limita il grafo a quei nodi (diagrammi).
func loadGraph(ctx context.Context, tx pgx.Tx, ids []string) (*Graph, error) {
	st, err := settings(ctx, tx)
	if err != nil {
		return nil, err
	}
	g := &Graph{Nodes: []Node{}, Edges: []Edge{}, EdgeTypes: []EdgeType{}, NodeTypes: []NamedKey{}, Teams: []NamedKey{}}
	q := archsql.New(tx)
	if ids != nil {
		rows, err := q.GraphNodesByIDs(ctx, archsql.GraphNodesByIDsParams{NodeTypes: st.NodeTypes, Ids: ids})
		if err != nil {
			return nil, err
		}
		g.Nodes = nodesFromRows(rows)
	} else {
		rows, err := q.GraphNodes(ctx, st.NodeTypes)
		if err != nil {
			return nil, err
		}
		g.Nodes = nodesFromRows(rows)
	}
	in := make(map[string]bool, len(g.Nodes))
	nodeIDs := make([]string, len(g.Nodes))
	for i, n := range g.Nodes {
		in[n.ID], nodeIDs[i] = true, n.ID
	}
	if g.Edges, err = graphEdges(ctx, q, nodeIDs); err != nil {
		return nil, err
	}
	for _, n := range g.Nodes {
		if n.ParentID != nil && in[*n.ParentID] {
			g.Edges = append(g.Edges, Edge{ID: "p:" + n.ID, Type: relHierarchy, Source: n.ID, Target: *n.ParentID})
		}
	}
	types, err := q.GraphEdgeTypes(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		g.EdgeTypes = append(g.EdgeTypes, EdgeType(t))
	}
	// La gerarchia: la capability padre dipende dalle sue figlie.
	g.EdgeTypes = append(g.EdgeTypes, EdgeType{Key: relHierarchy, OutwardName: "fa parte di", InwardName: "comprende", Category: catCapability, ImpactDirection: "reverse"})
	nodeTypes, err := q.GraphNodeTypes(ctx, st.NodeTypes)
	if err != nil {
		return nil, err
	}
	for _, t := range nodeTypes {
		g.NodeTypes = append(g.NodeTypes, NamedKey(t))
	}
	teams, err := q.GraphTeams(ctx)
	if err != nil {
		return nil, err
	}
	for _, t := range teams {
		g.Teams = append(g.Teams, NamedKey{Key: t.ID, Name: t.Name})
	}
	return g, nil
}

// graphEdges legge le relazioni dell'architettura tra i nodi indicati.
func graphEdges(ctx context.Context, q *archsql.Queries, nodeIDs []string) ([]Edge, error) {
	rows, err := q.GraphEdges(ctx, nodeIDs)
	if err != nil {
		return nil, err
	}
	edges := []Edge{}
	for _, r := range rows {
		e := Edge{ID: r.ID, Type: r.Key, Source: r.SourceID, Target: r.TargetID}
		// Gli attributi dipendono dallo schema del tipo di relazione: restano una mappa.
		if len(r.Attrs) > 0 {
			if err := json.Unmarshal(r.Attrs, &e.Attrs); err != nil {
				return nil, err
			}
		}
		if len(e.Attrs) == 0 {
			e.Attrs = nil
		}
		edges = append(edges, e)
	}
	return edges, nil
}

// Graph legge l'intero grafo del catalogo; serve il permesso di lettura del catalogo.
func (s *Service) Graph(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*Graph, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	return loadGraph(ctx, tx, nil)
}

// ---------------------------------------------------------------------------
// Analisi d'impatto

// ImpactItem è un elemento raggiunto da un'analisi d'impatto, al Level di distanza dalla radice; Via è la relazione con il livello precedente e
// Path le chiavi del percorso più breve.
type ImpactItem struct {
	Level       int     `json:"level"`
	ID          string  `json:"id"`
	Key         string  `json:"key"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	TypeName    string  `json:"type_name"`
	Code        *string `json:"code,omitempty"`
	Team        *string `json:"team,omitempty"`
	Criticality *string `json:"criticality,omitempty"`
	DORA        bool    `json:"dora"`
	State       string  `json:"state"`
	// Via: la relazione con il nodo del livello precedente, nel verso della dipendenza.
	Via string `json:"via"`
	// Path: le chiavi dal nodo di partenza a questo (percorso più breve).
	Path []string `json:"path"`
}

// ImpactResult è l'esito di un'analisi d'impatto da un elemento: Direction è dependents (chi dipende) o dependencies (da chi dipende).
// Cycles conta gli archi che tornano su un elemento già raggiunto, cioè le dipendenze circolari.
type ImpactResult struct {
	Root      Node         `json:"root"`
	Direction string       `json:"direction"` // dependents | dependencies
	Depth     int          `json:"depth"`
	Items     []ImpactItem `json:"items"`
	// Cycles: archi che tornano su un nodo già raggiunto (dipendenze circolari).
	Cycles int `json:"cycles"`
}

// adjacency costruisce le liste "chi dipende da chi" secondo il verso dei tipi.
type depEdge struct {
	to  string
	rel string // nome della relazione nel verso della lettura
}

func dependencyMaps(g *Graph) (dependents, dependencies map[string][]depEdge) {
	types := map[string]EdgeType{}
	for _, t := range g.EdgeTypes {
		types[t.Key] = t
	}
	dependents, dependencies = map[string][]depEdge{}, map[string][]depEdge{}
	for _, e := range g.Edges {
		t, ok := types[e.Type]
		if !ok || t.ImpactDirection == "none" {
			continue
		}
		// dependent dipende da dependency.
		dependent, dependency := e.Source, e.Target
		if t.ImpactDirection == "reverse" {
			dependent, dependency = e.Target, e.Source
		}
		// Il nome nel verso della lettura: da dependency verso chi ne dipende e viceversa.
		outName, inName := t.OutwardName, t.InwardName
		if t.ImpactDirection == "reverse" {
			outName, inName = t.InwardName, t.OutwardName
		}
		dependents[dependency] = append(dependents[dependency], depEdge{to: dependent, rel: inName})
		dependencies[dependent] = append(dependencies[dependent], depEdge{to: dependency, rel: outName})
	}
	return dependents, dependencies
}

const maxImpactDepth = 20

// Impact risponde a "cosa dipende da X" (dependents) o "da cosa dipende X"
// (dependencies) fino a depth livelli (0 = tutti). Visita in ampiezza: ogni nodo compare
// una volta, al livello più vicino; i cicli non fanno girare a vuoto la visita.
func (s *Service) Impact(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref, direction string, depth int) (*ImpactResult, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if direction == "" {
		direction = "dependents"
	}
	if direction != "dependents" && direction != "dependencies" {
		return nil, engine.InvalidValue("direction", "verso non ammesso (dependents, dependencies)")
	}
	if depth <= 0 || depth > maxImpactDepth {
		depth = maxImpactDepth
	}
	n, err := resolveNode(ctx, tx, ref, nil)
	if err != nil || n == nil {
		return nil, firstErr(err, engine.ErrNotFound)
	}
	g, err := loadGraph(ctx, tx, nil)
	if err != nil {
		return nil, err
	}
	return impactOn(g, n.ID, direction, depth)
}

func impactOn(g *Graph, rootID, direction string, depth int) (*ImpactResult, error) {
	byID := make(map[string]*Node, len(g.Nodes))
	for i := range g.Nodes {
		byID[g.Nodes[i].ID] = &g.Nodes[i]
	}
	root, ok := byID[rootID]
	if !ok {
		return nil, engine.InvalidCode("validation.architecture.graph_node_required", "ref", "l'elemento non è un nodo del grafo dell'architettura")
	}
	dependents, dependencies := dependencyMaps(g)
	adj := dependents
	if direction == "dependencies" {
		adj = dependencies
	}
	res := &ImpactResult{Root: *root, Direction: direction, Depth: depth, Items: []ImpactItem{}}
	seen := map[string][]string{rootID: {root.Key}}
	frontier := []string{rootID}
	for level := 1; level <= depth && len(frontier) > 0; level++ {
		var next []string
		for _, id := range frontier {
			for _, e := range adj[id] {
				if _, ok := seen[e.to]; ok {
					continue
				}
				nd := byID[e.to]
				path := append(append([]string{}, seen[id]...), nd.Key)
				seen[e.to] = path
				next = append(next, e.to)
				res.Items = append(res.Items, ImpactItem{Level: level, ID: nd.ID, Key: nd.Key, Name: nd.Name, Type: nd.Type, TypeName: nd.TypeName,
					Code: nd.Code, Team: nd.Team, Criticality: nd.Criticality, DORA: nd.DORA, State: nd.State, Via: e.rel, Path: path})
			}
		}
		frontier = next
	}
	// Cycles conta gli archi che chiudono un ciclo tra i nodi raggiunti (i percorsi
	// alternativi verso lo stesso nodo non sono cicli).
	res.Cycles = countCycles(adj, seen)
	return res, nil
}

// countCycles conta i nodi raggiunti che fanno parte di un ciclo (ricerca in profondità
// con colori, iterativa per non esaurire lo stack su grafi grandi).
func countCycles(adj map[string][]depEdge, reach map[string][]string) int {
	const white, grey, black = 0, 1, 2
	color := map[string]int{}
	back := 0
	starts := make([]string, 0, len(reach))
	for id := range reach {
		starts = append(starts, id)
	}
	sort.Strings(starts)
	for _, start := range starts {
		if color[start] != white {
			continue
		}
		type frame struct {
			id string
			i  int
		}
		stack := []frame{{start, 0}}
		color[start] = grey
		for len(stack) > 0 {
			f := &stack[len(stack)-1]
			if f.i < len(adj[f.id]) {
				to := adj[f.id][f.i].to
				f.i++
				if _, ok := reach[to]; !ok {
					continue
				}
				switch color[to] {
				case grey:
					back++
				case white:
					color[to] = grey
					stack = append(stack, frame{to, 0})
				}
				continue
			}
			color[f.id] = black
			stack = stack[:len(stack)-1]
		}
	}
	return back
}

// ImpactCSV è l'elenco dell'analisi d'impatto da scaricare (separatore ";" per Excel).
func ImpactCSV(r *ImpactResult) []byte {
	var b bytes.Buffer
	b.WriteString(bom)
	w := csv.NewWriter(&b)
	w.Comma = ';'
	verso := "dipendono da"
	if r.Direction == "dependencies" {
		verso = "da cui dipende"
	}
	_ = w.Write([]string{"# Analisi d'impatto: elementi che " + verso + " " + r.Root.Key + " " + r.Root.Name, "", "", "", "", "", "", "", "", time.Now().Format(time.DateOnly)})
	_ = w.Write([]string{"livello", "chiave", "nome", "tipo", "codice", "team", "criticita", "dora", "fase", "relazione", "percorso"})
	for _, it := range r.Items {
		dora := "no"
		if it.DORA {
			dora = "sì"
		}
		crit := ""
		if it.Criticality != nil {
			crit = critNames[*it.Criticality]
		}
		_ = w.Write([]string{strconv.Itoa(it.Level), it.Key, it.Name, it.TypeName, sqlval.Deref(it.Code), sqlval.Deref(it.Team), crit, dora, it.State, it.Via,
			strings.Join(it.Path, " → ")})
	}
	w.Flush()
	return b.Bytes()
}

// bom fa riconoscere a Excel il file come UTF-8.
const bom = "\ufeff"
