package devsecops

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Percorso della dipendenza: un pacchetto vulnerabile è dichiarato dal servizio (diretta) o lo
// porta un'altra libreria (transitiva)? Lo dice il grafo dello SBOM (sbom_edges, riempito da sbom.go:
// CycloneDX «dependencies», SPDX «relationships»). Se il grafo non c'è, o il pacchetto non è
// raggiungibile dalla radice, il percorso resta «non disponibile» e dice perché: non si indovina.

// Motivi per cui il percorso non è disponibile.
const (
	PathNoSBOM       = "no_sbom"       // nessuno SBOM contiene il pacchetto
	PathNoGraph      = "no_graph"      // lo SBOM c'è ma non riporta le dipendenze
	PathNotReachable = "not_reachable" // il grafo c'è ma da lui non si arriva al pacchetto
)

// DepPath dice come un pacchetto arriva in un servizio. Kind: «direct» (lo dichiara il servizio),
// «transitive» (lo porta un'altra libreria: Via è la catena dalla più vicina alla radice) o
// «unknown» (Reason dice perché).
type DepPath struct {
	Kind   string   `json:"kind"`
	Via    []string `json:"via"`
	Reason string   `json:"reason,omitempty"`
	// Scope: l'ambito dichiarato dallo SBOM per il pacchetto (required, optional, excluded,
	// development), vuoto se lo SBOM non lo dice. Solo «development» e «excluded» dicono «non
	// finisce nel prodotto»; il resto non si interpreta.
	Scope string `json:"scope"`
}

// maxPathRemedies: quanti rimedi di tipo libreria ricevono il percorso in una sola lettura.
const maxPathRemedies = 300

// remedyPaths riempie Path dei rimedi di tipo libreria.
func (s *Service) remedyPaths(ctx context.Context, tx pgx.Tx, items []Remedy) error {
	graphs := map[string]*sbomGraph{}
	n := 0
	for i := range items {
		r := &items[i]
		if r.Kind != RemedyLibrary || r.Layer != "app" {
			continue
		}
		if n++; n > maxPathRemedies {
			break
		}
		p, err := pathOf(ctx, tx, graphs, r)
		if err != nil {
			return err
		}
		r.Path = p
	}
	return nil
}

// sbomGraph è il grafo di uno SBOM: per ogni componente, da chi dipende; roots sono i componenti
// dichiarati dalla radice (il servizio stesso).
type sbomGraph struct {
	roots []string
	next  map[string][]string
}

func loadGraph(ctx context.Context, tx pgx.Tx, sbomID string) (*sbomGraph, error) {
	rows, err := tx.Query(ctx, "select coalesce(from_component_id::text, ''), to_component_id::text from sbom_edges where sbom_id = $1", sbomID)
	if err != nil {
		return nil, err
	}
	g := &sbomGraph{next: map[string][]string{}}
	var from, to string
	if _, err := pgx.ForEachRow(rows, []any{&from, &to}, func() error {
		if from == "" {
			g.roots = append(g.roots, to)
		} else {
			g.next[from] = append(g.next[from], to)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return g, nil
}

// shortestPath è il percorso più corto dalla radice a target, come elenco di componenti dal primo
// dichiarato dal servizio fino a target compreso; nil se non ci si arriva.
func (g *sbomGraph) shortestPath(target string) []string {
	prev := map[string]string{}
	queue := []string{}
	for _, r := range g.roots {
		if _, seen := prev[r]; !seen {
			prev[r] = ""
			queue = append(queue, r)
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if cur == target {
			var path []string
			for at := cur; at != ""; at = prev[at] {
				path = append([]string{at}, path...)
			}
			return path
		}
		for _, nx := range g.next[cur] {
			if _, seen := prev[nx]; !seen {
				prev[nx] = cur
				queue = append(queue, nx)
			}
		}
	}
	return nil
}

func pathOf(ctx context.Context, tx pgx.Tx, graphs map[string]*sbomGraph, r *Remedy) (*DepPath, error) {
	purl := ""
	if r.PURL != nil {
		purl = *r.PURL
	}
	// Lo SBOM più recente del servizio che contiene il pacchetto: per purl, o per nome e versione se lo
	// SBOM li scrive diversamente dallo scanner.
	var sbomID, compID string
	var hasGraph bool
	var scope *string
	err := tx.QueryRow(ctx, `select b.id::text, b.has_graph, c.id::text, sc.scope
		from sboms b join sbom_components sc on sc.tenant_id = b.tenant_id and sc.sbom_id = b.id
		join components c on c.tenant_id = sc.tenant_id and c.id = sc.component_id
		where b.service_id = $1 and (c.purl = $2 or (lower(c.name) = lower($3) and ltrim(coalesce(c.version, ''), 'vV') = ltrim($4, 'vV')))
		order by b.received_at desc, (c.purl = $2) desc limit 1`, r.ServiceID, purl, r.Package, r.Current).Scan(&sbomID, &hasGraph, &compID, &scope)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return &DepPath{Kind: "unknown", Via: []string{}, Reason: PathNoSBOM}, nil
		}
		return nil, err
	}
	out := &DepPath{Kind: "unknown", Via: []string{}}
	if scope != nil {
		out.Scope = *scope
	}
	if !hasGraph {
		out.Reason = PathNoGraph
		return out, nil
	}
	g := graphs[sbomID]
	if g == nil {
		if g, err = loadGraph(ctx, tx, sbomID); err != nil {
			return nil, err
		}
		graphs[sbomID] = g
	}
	path := g.shortestPath(compID)
	if path == nil {
		out.Reason = PathNotReachable
		return out, nil
	}
	if len(path) == 1 {
		out.Kind = "direct"
		return out, nil
	}
	out.Kind = "transitive"
	names, err := componentNames(ctx, tx, path[:len(path)-1])
	if err != nil {
		return nil, err
	}
	for _, id := range path[:len(path)-1] {
		out.Via = append(out.Via, names[id])
	}
	return out, nil
}

// componentNames: «nome versione» di ogni componente, per scrivere la catena.
func componentNames(ctx context.Context, tx pgx.Tx, ids []string) (map[string]string, error) {
	rows, err := tx.Query(ctx, "select id::text, name, coalesce(version, '') from components where id = any($1::uuid[])", ids)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	var id, name, ver string
	_, err = pgx.ForEachRow(rows, []any{&id, &name, &ver}, func() error {
		out[id] = strings.TrimSpace(name + " " + ver)
		return nil
	})
	return out, err
}

// findingPath è il percorso della dipendenza di una vulnerabilità sola (il dettaglio).
func findingPath(ctx context.Context, tx pgx.Tx, v VulnItem) (*DepPath, error) {
	if v.ServiceID == nil || v.Package == nil || v.Layer == nil || *v.Layer != "app" {
		return nil, nil
	}
	r := &Remedy{ServiceID: *v.ServiceID, Package: *v.Package, Layer: *v.Layer}
	if v.Version != nil {
		r.Current = *v.Version
	}
	var purl *string
	if err := tx.QueryRow(ctx, "select c.purl from findings f join components c on c.tenant_id = f.tenant_id and c.id = f.component_id where f.id = $1", v.ID).Scan(&purl); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	r.PURL = purl
	return pathOf(ctx, tx, map[string]*sbomGraph{}, r)
}
