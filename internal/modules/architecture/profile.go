package architecture

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
)

// ProfileTech è una tecnologia usata dall'applicazione nel suo profilo, con i giorni alla scadenza.
type ProfileTech struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version"`
	EndOfSupport *Day   `json:"end_of_support"`
	EndOfLife    *Day   `json:"end_of_life"`
	DaysLeft     *int   `json:"days_left"`
}

// ProfileCap è una capability che l'elemento sostiene o realizza, con il percorso nell'albero.
type ProfileCap struct {
	ID   string   `json:"id"`
	Key  string   `json:"key"`
	Name string   `json:"name"`
	Path []string `json:"path"`
}

// Profile è la scheda d'architettura di un elemento: le sue relazioni, capability e tecnologie e quante applicazioni dipendono da lui o da cui dipende.
type Profile struct {
	Node          Node           `json:"node"`
	Relations     []Relation     `json:"relations"`
	Capabilities  []ProfileCap   `json:"capabilities"`
	Technologies  []ProfileTech  `json:"technologies"`
	TimeNote      string         `json:"time_note"`
	Exposure      string         `json:"exposure"`   // la più aperta tra le installazioni attive, detta dalle pipeline; vuota se non si sa
	Dependents    int            `json:"dependents"` // applicazioni che dipendono, a tutti i livelli
	DirectDepends int            `json:"direct_dependents"`
	Dependencies  int            `json:"dependencies"` // elementi da cui dipende, a tutti i livelli
	EOSDays       *int           `json:"end_of_support_days"`
	RelationTypes []RelationType `json:"relation_types"`
}

// Profile compone la scheda d'architettura di un elemento indicato per id, chiave, codice o nome; serve il permesso di lettura del catalogo.
func (s *Service) Profile(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*Profile, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	n, err := resolveNode(ctx, tx, ref, nil)
	if err != nil || n == nil {
		return nil, firstErr(err, engine.ErrNotFound)
	}
	g, err := loadGraph(ctx, tx, nil)
	if err != nil {
		return nil, err
	}
	p := &Profile{Relations: []Relation{}, Capabilities: []ProfileCap{}, Technologies: []ProfileTech{}}
	if err := p.fillFromGraph(g, n); err != nil {
		return nil, err
	}
	if p.Relations, err = s.Relations(ctx, tx, actor, "", n.ID); err != nil {
		return nil, err
	}
	if p.RelationTypes, err = s.RelationTypes(ctx, tx, actor); err != nil {
		return nil, err
	}
	if n.TypeKey == AppType || n.TypeKey == AssetType {
		if err := p.fillCapabilities(ctx, tx, n); err != nil {
			return nil, err
		}
	}
	if n.TypeKey == AppType {
		if err := p.fillApplication(ctx, tx, n); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// fillFromGraph trova il nodo nel grafo e conta dipendenti e dipendenze.
func (p *Profile) fillFromGraph(g *Graph, n *nodeRef) error {
	found := false
	byID := map[string]*Node{}
	for i := range g.Nodes {
		byID[g.Nodes[i].ID] = &g.Nodes[i]
		if g.Nodes[i].ID == n.ID {
			p.Node, found = g.Nodes[i], true
		}
	}
	if !found {
		return engine.InvalidCode("validation.architecture.graph_node_required", "ref", "l'elemento non è un nodo del grafo dell'architettura")
	}
	dependents, dependencies := dependencyMaps(g)
	isApp := func(x *Node) bool { return x.Type == AppType }
	p.Dependents = len(reachable(dependents, n.ID, isApp, byID))
	p.Dependencies = len(reachable(dependencies, n.ID, func(*Node) bool { return true }, byID))
	for _, e := range dependents[n.ID] {
		if x, ok := byID[e.to]; ok && isApp(x) {
			p.DirectDepends++
		}
	}
	return nil
}

// fillCapabilities elenca le capability che l'elemento supporta.
func (p *Profile) fillCapabilities(ctx context.Context, tx pgx.Tx, n *nodeRef) error {
	caps, err := capabilities(ctx, tx, "")
	if err != nil {
		return err
	}
	for _, c := range caps {
		linked := false
		for _, a := range c.Apps {
			linked = linked || a.ID == n.ID
		}
		for _, a := range c.Assets {
			linked = linked || a.ID == n.ID
		}
		if linked {
			p.Capabilities = append(p.Capabilities, ProfileCap{ID: c.ID, Key: c.Key, Name: c.Name, Path: c.Path})
		}
	}
	return nil
}

// fillApplication aggiunge la nota TIME, le tecnologie e i giorni al fine supporto più vicino.
func (p *Profile) fillApplication(ctx context.Context, tx pgx.Tx, n *nodeRef) error {
	q := archsql.New(tx)
	note, err := q.ApplicationTimeNote(ctx, n.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	p.TimeNote = note
	about, err := q.LandscapeApplications(ctx, []string{n.ID})
	if err != nil {
		return err
	}
	for _, a := range about {
		p.Exposure = a.Exposure
	}
	techs, err := q.ApplicationTechnologies(ctx, n.ID)
	if err != nil {
		return err
	}
	for _, r := range techs {
		t := ProfileTech{ID: r.ID, Name: r.Name, Version: r.Version, EndOfSupport: dayOf(r.EndOfSupport), EndOfLife: dayOf(r.EndOfLife)}
		t.DaysLeft = daysLeft(t.EndOfSupport, t.EndOfLife)
		p.Technologies = append(p.Technologies, t)
		if t.DaysLeft != nil && (p.EOSDays == nil || *t.DaysLeft < *p.EOSDays) {
			v := *t.DaysLeft
			p.EOSDays = &v
		}
	}
	return nil
}
