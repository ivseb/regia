package architecture

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/sqlval"
)

// CensusLink è una dipendenza scritta fra due elementi del catalogo. Data dice che cosa ci passa, Protocol come.
type CensusLink struct {
	Source   string `json:"source"`
	Name     string `json:"name"`
	Target   string `json:"target"`
	Protocol string `json:"protocol,omitempty"`
	Data     string `json:"data,omitempty"`
}

// CensusApp è ciò che il catalogo sa di un'applicazione, in una scheda: serve a chi deve parlarne altrove senza aprire
// la mappa.
type CensusApp struct {
	ID          string       `json:"id"`
	Key         string       `json:"key"`
	Name        string       `json:"name"`
	Code        string       `json:"code,omitempty"`
	Summary     string       `json:"summary,omitempty"`
	Criticality string       `json:"criticality,omitempty"`
	Data        string       `json:"data,omitempty"`
	Team        string       `json:"team,omitempty"`
	Exposure    string       `json:"exposure,omitempty"`
	Links       []CensusLink `json:"links"`
}

// Census elenca le applicazioni che chi chiede può aprire, con le loro dipendenze. Un collegamento con un elemento che
// non può vedere non compare.
func (s *Service) Census(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]CensusApp, error) {
	apps, err := s.Landscape(ctx, tx, actor)
	if err != nil {
		return nil, err
	}
	g, err := loadGraph(ctx, tx, nil)
	if err != nil {
		return nil, err
	}
	onlyDependencies(g)
	ids := make([]string, len(g.Nodes))
	for i, n := range g.Nodes {
		ids[i] = n.ID
	}
	if ids, err = s.eng.VisibleElementIDs(ctx, tx, actor, ids); err != nil {
		return nil, err
	}
	return censusOf(g, apps, ids), nil
}

func censusOf(g *Graph, apps []LandscapeApp, visible []string) []CensusApp {
	seen := map[string]bool{}
	for _, id := range visible {
		seen[id] = true
	}
	nodes, names := map[string]Node{}, map[string]string{}
	for _, n := range g.Nodes {
		if seen[n.ID] {
			nodes[n.ID] = n
		}
	}
	for _, t := range g.EdgeTypes {
		names[t.Key] = t.OutwardName
	}
	links := map[string][]CensusLink{}
	for _, e := range g.Edges {
		from, ok := nodes[e.Source]
		to, both := nodes[e.Target]
		if !ok || !both {
			continue
		}
		l := CensusLink{Source: from.Name, Name: names[e.Type], Target: to.Name, Protocol: attrText(e.Attrs, "protocol"), Data: attrText(e.Attrs, "data")}
		links[e.Source] = append(links[e.Source], l)
		links[e.Target] = append(links[e.Target], l)
	}
	out := []CensusApp{}
	for _, a := range apps {
		n, ok := nodes[a.ID]
		if !ok || a.Joined {
			continue
		}
		c := CensusApp{ID: n.ID, Key: n.Key, Name: n.Name, Summary: a.Summary, Data: a.DataClassification, Exposure: a.Exposure, Links: links[n.ID]}
		c.Code, c.Criticality, c.Team = sqlval.Deref(n.Code), sqlval.Deref(n.Criticality), sqlval.Deref(n.Team)
		if c.Links == nil {
			c.Links = []CensusLink{}
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b CensusApp) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

func attrText(attrs map[string]any, key string) string {
	if v, ok := attrs[key]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}
