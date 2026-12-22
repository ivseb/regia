package architecture

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/sqlval"
)

// I nodi locali hanno un identificatore distinto dagli elementi del catalogo.
// Le frecce di proposta non entrano mai nelle visite del grafo.
type DraftEdge struct {
	Source string `json:"source"`
	Target string `json:"target"`
	Label  string `json:"label"`
}
type Revision struct {
	Version   int       `json:"version"`
	Name      string    `json:"name"`
	UpdatedAt time.Time `json:"updated_at"`
	UpdatedBy *string   `json:"updated_by"`
}
type DiagramRef struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	Type  string `json:"type"`
}

func (l *DiagramLayout) catalogueIDs() []string {
	ids := []string{}
	for _, n := range l.Nodes {
		if !strings.HasPrefix(n.ID, "p-") {
			ids = append(ids, n.ID)
		}
	}
	return ids
}

func (l *DiagramLayout) validateProposals(seen map[string]bool) error {
	if len(l.Proposals) > 4000 || (l.C4 != nil && (len(l.Proposals) > 0 || len(l.Nodes) > 0)) {
		return engine.InvalidValue("layout", "proposte non valide per questa vista")
	}
	pairs := map[[2]string]bool{}
	for i := range l.Proposals {
		e := &l.Proposals[i]
		e.Label = strings.TrimSpace(e.Label)
		k := [2]string{e.Source, e.Target}
		if !seen[e.Source] || !seen[e.Target] || e.Source == e.Target || e.Label == "" || len(e.Label) > 200 || pairs[k] {
			return engine.InvalidValue("layout", "controlla estremi, duplicati e nome della freccia proposta")
		}
		pairs[k] = true
	}
	return nil
}

func (s *Service) additions(ctx context.Context, tx pgx.Tx, actor engine.Actor, v *DiagramView) error {
	q := archsql.New(tx)
	revs, err := q.DiagramRevisions(ctx, v.ID)
	if err != nil {
		return err
	}
	v.Revisions = make([]Revision, len(revs))
	for i, r := range revs {
		v.Revisions[i] = Revision{Version: int(r.Version), Name: r.Name, UpdatedAt: r.UpdatedAt, UpdatedBy: r.UpdatedBy}
	}
	ids, err := q.DiagramRefIDs(ctx, v.ID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		el, err := s.eng.Get(ctx, tx, actor, id)
		if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			continue
		}
		if err != nil {
			return err
		}
		if el.Key != "" {
			v.Refs = append(v.Refs, DiagramRef{el.Key, el.Title, el.TypeName})
		}
	}
	return nil
}

func (s *Service) RelatedDiagrams(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) ([]Diagram, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	e, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	rows, err := archsql.New(tx).DiagramsReferencing(ctx, e.ID)
	if err != nil {
		return nil, err
	}
	return diagramsFromRows(asDiagramRows(rows))
}

type DiagramAction struct {
	Action   string     `json:"action"`
	Version  int        `json:"version"`
	Revision int        `json:"revision"`
	Ref      string     `json:"ref"`
	Node     string     `json:"node"`
	Code     string     `json:"code"`
	Edge     *DraftEdge `json:"edge"`
	Relation string     `json:"relation"`
}

// diagramRevision legge una revisione; un numero fuori dall'intervallo di un int4 è un errore, non un'altra revisione.
func diagramRevision(ctx context.Context, q *archsql.Queries, id string, revision int) (archsql.DiagramRevisionRow, error) {
	version, err := sqlval.Int32(revision)
	if err != nil {
		return archsql.DiagramRevisionRow{}, err
	}
	rev, err := q.DiagramRevision(ctx, archsql.DiagramRevisionParams{DiagramID: id, Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return rev, engine.ErrNotFound
	}
	return rev, err
}

// elementIDPayload è il contenuto della traccia di un elemento collegato o scollegato da un diagramma.
type elementIDPayload struct {
	ElementID string `json:"element_id"`
}

// La registrazione di un singolo oggetto nel catalogo e l'aggiornamento della
// proposta condividono transazione, permessi, convalide e controllo di versione.
func (s *Service) ActOnDiagram(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, a DiagramAction) (*DiagramView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	q := archsql.New(tx)
	version, err := q.LockDiagramVersion(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if a.Version != int(version) {
		return nil, engine.ErrConflict
	}
	d, err := s.DiagramView(ctx, tx, actor, id)
	if err != nil {
		return nil, err
	}
	in := DiagramInput{Version: a.Version, Layout: &d.Layout}
	switch a.Action {
	case "link", "unlink":
		el, err := s.eng.Get(ctx, tx, actor, strings.TrimSpace(a.Ref))
		if err != nil {
			return nil, err
		}
		if el.Key == "" {
			return nil, engine.ErrNotFound
		}
		if a.Action == "link" {
			err = q.LinkDiagramElement(ctx, archsql.LinkDiagramElementParams{DiagramID: id, ElementID: el.ID})
		} else {
			err = q.UnlinkDiagramElement(ctx, archsql.UnlinkDiagramElementParams{DiagramID: id, ElementID: el.ID})
		}
		if err != nil {
			return nil, err
		}
		if err = s.auditEA(ctx, tx, actor, "diagram."+a.Action, "diagram", id, elementIDPayload{ElementID: el.ID}); err != nil {
			return nil, err
		}
		return s.DiagramView(ctx, tx, actor, id)
	case "restore":
		rev, err := diagramRevision(ctx, q, id, a.Revision)
		if err != nil {
			return nil, err
		}
		in.Name, in.Kind, in.Description = &rev.Name, &rev.Kind, &rev.Description
		in.Layout = &DiagramLayout{}
		if err = json.Unmarshal(rev.Layout, in.Layout); err != nil {
			return nil, err
		}
	case "application", "match":
		if !strings.HasPrefix(a.Node, "p-") {
			return nil, engine.ErrNotFound
		}
		found := false
		for i, n := range d.Layout.Nodes {
			if n.ID != a.Node {
				continue
			}
			if n.Shape != "application" {
				return nil, engine.InvalidValue("node", "seleziona una proposta di applicazione")
			}
			var app *Application
			if a.Action == "application" {
				a.Code = strings.TrimSpace(a.Code)
				if a.Code == "" {
					return nil, engine.InvalidValue("code", "indica il codice della nuova applicazione")
				}
				app, err = s.CreateApplication(ctx, tx, actor, ApplicationInput{Name: &n.Title, Code: &a.Code})
			} else {
				if !uuidRe.MatchString(a.Ref) {
					return nil, engine.ErrNotFound
				}
				app, err = s.Application(ctx, tx, a.Ref)
			}
			if err != nil {
				return nil, err
			}
			if app == nil {
				return nil, engine.ErrNotFound
			}
			for _, other := range d.Layout.Nodes {
				if other.ID == app.ID {
					return nil, engine.InvalidValue("node", "applicazione già nella vista")
				}
			}
			d.Layout.Nodes[i] = DiagramNode{ID: app.ID, X: n.X, Y: n.Y, Group: n.Group}
			for j := range d.Layout.Proposals {
				e := &d.Layout.Proposals[j]
				if e.Source == a.Node {
					e.Source = app.ID
				}
				if e.Target == a.Node {
					e.Target = app.ID
				}
			}
			found = true
			break
		}
		if !found {
			return nil, engine.ErrNotFound
		}
	case "relation":
		if a.Edge == nil || !uuidRe.MatchString(a.Edge.Source) || !uuidRe.MatchString(a.Edge.Target) {
			return nil, engine.InvalidValue("edge", "scegli due elementi di catalogo")
		}
		found := false
		for i, e := range d.Layout.Proposals {
			if e != *a.Edge {
				continue
			}
			if _, err = s.CreateRelation(ctx, tx, actor, RelationInput{Type: a.Relation, Source: e.Source, Target: e.Target}); err != nil {
				return nil, err
			}
			d.Layout.Proposals = append(d.Layout.Proposals[:i], d.Layout.Proposals[i+1:]...)
			d.Layout.EdgeTypes = nil
			found = true
			break
		}
		if !found {
			return nil, engine.ErrNotFound
		}
	default:
		return nil, engine.InvalidValue("action", "azione sconosciuta")
	}
	return s.UpdateDiagram(ctx, tx, actor, id, in)
}
