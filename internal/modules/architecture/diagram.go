package architecture

// Diagrammi: viste salvate del grafo. Il layout conserva
// solo gli id dei nodi con le posizioni fissate dall'utente e le annotazioni; nomi, dati e
// archi si leggono dal grafo a ogni apertura, così il diagramma segue i cambiamenti.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// DiagramNode è un elemento del catalogo posizionato in un diagramma libero (x, y); Title, Shape e Group sono scelte di disegno.
type DiagramNode struct {
	Title string  `json:"title,omitempty"`
	Shape string  `json:"shape,omitempty"`
	Group string  `json:"group,omitempty"`
	ID    string  `json:"id"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// DiagramNote è una nota di testo libera posizionata nel diagramma, senza legame con il catalogo.
type DiagramNote struct {
	ID   string  `json:"id"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w,omitempty"`
	Text string  `json:"text"`
}

// DiagramLayout è il contenuto disegnato di un diagramma: nodi, note, tipi di relazione da mostrare (vuoto = tutti) e,
// per i diagrammi C4, la specifica da cui il modello genera i nodi e le posizioni scelte dalla persona.
type DiagramLayout struct {
	Proposals []DraftEdge   `json:"proposals,omitempty"`
	Nodes     []DiagramNode `json:"nodes"`
	Notes     []DiagramNote `json:"notes"`
	// EdgeTypes: tipi di relazione da mostrare (vuoto = tutti).
	EdgeTypes []string `json:"edge_types,omitempty"`
	// Specifica dei diagrammi C4 generati (c4.go); in quel caso i nodi vengono dal modello.
	C4 *C4Spec `json:"c4,omitempty"`
	// Pos: posizioni scelte dall'utente nei diagrammi C4, per chiave del riquadro.
	Pos map[string]DiagramPos `json:"pos,omitempty"`
}

// DiagramPos è la posizione scelta dalla persona per un riquadro di un diagramma C4.
type DiagramPos struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

// Diagram è un diagramma di architettura salvato, libero o C4. Version cresce a ogni modifica e serve a non
// sovrascrivere il lavoro di un'altra persona; NodeCount è il numero di nodi disegnati.
type Diagram struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	Kind        string        `json:"kind"`
	Description string        `json:"description"`
	Version     int           `json:"version"`
	Layout      DiagramLayout `json:"layout"`
	NodeCount   int           `json:"node_count"`
	CreatedBy   *string       `json:"created_by"`
	UpdatedBy   *string       `json:"updated_by"`
	UpdatedAt   time.Time     `json:"updated_at"`
}

// DiagramView è il diagramma con i dati attuali dei suoi nodi e gli archi tra di loro.
type DiagramView struct {
	Revisions []Revision   `json:"revisions,omitempty"`
	Refs      []DiagramRef `json:"refs,omitempty"`
	Diagram
	Nodes     []Node     `json:"nodes"`
	Edges     []Edge     `json:"edges"`
	EdgeTypes []EdgeType `json:"edge_types"`
	// Missing: nodi del layout che non esistono più (cancellati o non più nodi del grafo).
	Missing int `json:"missing"`
	// Il modello calcolato, per i diagrammi C4 generati.
	C4 *C4Model `json:"c4,omitempty"`
}

var diagramKinds = map[string]bool{"c4_context": true, "c4_container": true, "c4_component": true, "capability_map": true, "dependency": true, "archimate": true, "free": true}

// diagramRow è la riga di un diagramma, uguale per l'elenco, la lettura per identificativo e la ricerca per elemento.
type diagramRow = archsql.ListDiagramsRow

// asDiagramRows porta le righe delle altre due letture allo stesso tipo.
func asDiagramRows[R archsql.DiagramByIDRow | archsql.DiagramsReferencingRow](rows []R) []diagramRow {
	out := make([]diagramRow, len(rows))
	for i, r := range rows {
		out[i] = diagramRow(r)
	}
	return out
}

func diagramsFromRows(rows []diagramRow) ([]Diagram, error) {
	out := make([]Diagram, 0, len(rows))
	for _, r := range rows {
		d := Diagram{ID: r.ID, Name: r.Name, Kind: r.Kind, Description: r.Description, Version: int(r.Version),
			NodeCount: int(r.NodeCount), CreatedBy: r.CreatedBy, UpdatedBy: r.UpdatedBy, UpdatedAt: r.UpdatedAt}
		err := json.Unmarshal(r.Layout, &d.Layout)
		if d.Layout.Nodes == nil {
			d.Layout.Nodes = []DiagramNode{}
		}
		if d.Layout.Notes == nil {
			d.Layout.Notes = []DiagramNote{}
		}
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// Diagrams elenca i diagrammi salvati; serve il permesso di lettura del catalogo.
func (s *Service) Diagrams(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Diagram, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	rows, err := archsql.New(tx).ListDiagrams(ctx)
	if err != nil {
		return nil, err
	}
	return diagramsFromRows(rows)
}

// DiagramView restituisce un diagramma con i dati attuali dei nodi e gli archi tra di loro; ErrNotFound se l'id non è valido o non esiste.
func (s *Service) DiagramView(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) (*DiagramView, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	rows, err := archsql.New(tx).DiagramByID(ctx, id)
	if err != nil {
		return nil, err
	}
	list, err := diagramsFromRows(asDiagramRows(rows))
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	v := &DiagramView{Diagram: list[0]}
	if err := s.additions(ctx, tx, actor, v); err != nil {
		return nil, err
	}
	if c := v.Layout.C4; c != nil {
		v.Nodes, v.Edges, v.EdgeTypes = []Node{}, []Edge{}, []EdgeType{}
		if v.C4, err = s.c4Model(ctx, tx, c); err != nil {
			return nil, err
		}
		return v, nil
	}
	ids := v.Layout.catalogueIDs()
	g, err := loadGraph(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	v.Nodes, v.EdgeTypes = g.Nodes, g.EdgeTypes
	v.Edges = []Edge{}
	keep := map[string]bool{}
	for _, t := range v.Layout.EdgeTypes {
		keep[t] = true
	}
	for _, e := range g.Edges {
		if len(keep) == 0 || keep[e.Type] {
			v.Edges = append(v.Edges, e)
		}
	}
	v.Missing = len(ids) - len(g.Nodes)
	return v, nil
}

func isC4Kind(k string) bool {
	return k == C4Context || k == C4Container || k == C4Component
}

// errC4Generate: i diagrammi C4 si calcolano dal modello (POST /diagrams/c4), non si disegnano a mano.
func errC4Generate() error {
	return engine.InvalidCode("validation.architecture.c4_generate", "kind", "i diagrammi C4 si generano da un'applicazione o da un asset logico (POST /api/v1/architecture/diagrams/c4 con root_id e level)")
}

// DiagramInput è la creazione o la modifica di un diagramma. In modifica un campo nil resta invariato e Version deve
// essere quella corrente; Ref, solo alla creazione, collega il diagramma a un elemento nella stessa transazione.
type DiagramInput struct {
	Ref         string         `json:"ref"` // solo alla creazione, per collegare il lavoro nella stessa transazione
	Name        *string        `json:"name"`
	Kind        *string        `json:"kind"`
	Description *string        `json:"description"`
	Layout      *DiagramLayout `json:"layout"`
	Version     int            `json:"version"`
}

const (
	maxDiagramNodes = 2000
	maxDiagramNotes = 300
)

func (in *DiagramInput) validate() error {
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		if n == "" || len(n) > 200 {
			return engine.TooLong("name", 200, "nome obbligatorio, massimo 200 caratteri")
		}
		in.Name = &n
	}
	if in.Kind != nil && !diagramKinds[*in.Kind] {
		return engine.InvalidValue("kind", "tipo di diagramma non ammesso (dependency, capability_map, c4_context, c4_container, c4_component, archimate, free)")
	}
	if in.Description != nil && len(*in.Description) > 4000 {
		return engine.TooLong("description", 4000, "descrizione troppo lunga (massimo 4000 caratteri)")
	}
	if l := in.Layout; l != nil {
		if err := l.validate(); err != nil {
			return err
		}
	}
	return nil
}

// validate controlla il layout e ne normalizza nodi, annotazioni e posizioni.
func (l *DiagramLayout) validate() error {
	if len(l.Nodes) > maxDiagramNodes {
		return engine.InvalidParams("validation.architecture.diagram_nodes_max", "layout", map[string]any{"max": maxDiagramNodes}, "al massimo %d nodi per diagramma", maxDiagramNodes)
	}
	if len(l.Notes) > maxDiagramNotes {
		return engine.InvalidParams("validation.architecture.diagram_notes_max", "layout", map[string]any{"max": maxDiagramNotes}, "al massimo %d annotazioni per diagramma", maxDiagramNotes)
	}
	seen, err := l.normalizeNodes()
	if err != nil {
		return err
	}
	if err := l.validateProposals(seen); err != nil {
		return err
	}
	if err := l.normalizeNotes(); err != nil {
		return err
	}
	if l.C4 != nil {
		if err := validateC4(l.C4); err != nil {
			return err
		}
	}
	if len(l.Pos) > maxDiagramNodes {
		return engine.InvalidCode("validation.architecture.diagram_positions_too_many", "layout", "troppe posizioni")
	}
	for k, p := range l.Pos {
		if len(k) > 80 || !finite(p.X) || !finite(p.Y) {
			return engine.InvalidCode("validation.architecture.diagram_box_position", "layout", "posizione del riquadro fuori scala")
		}
	}
	if len(l.EdgeTypes) > 50 {
		return engine.InvalidCode("validation.architecture.diagram_relation_types_too_many", "layout", "troppi tipi di relazione")
	}
	if l.Notes == nil {
		l.Notes = []DiagramNote{}
	}
	return nil
}

// validNode controlla un nodo del layout: un elemento del catalogo o una forma proposta.
func validNode(n DiagramNode) error {
	if len(n.Group) > 80 {
		return engine.InvalidValue("group", "gruppo troppo lungo")
	}
	if strings.HasPrefix(n.ID, "p-") {
		if !uuidRe.MatchString(n.ID[2:]) || n.Title == "" || len(n.Title) > 180 || (n.Shape != "application" && n.Shape != "database" && n.Shape != "service" && n.Shape != "actor" && n.Shape != "process") {
			return engine.InvalidValue("layout", "controlla la forma proposta")
		}
	} else if !uuidRe.MatchString(n.ID) || n.Shape != "" || n.Title != "" {
		return engine.InvalidValue("layout", "nodo %q non valido", n.ID)
	}
	return nil
}

// normalizeNodes pulisce i nodi, toglie i doppioni e restituisce gli id visti.
func (l *DiagramLayout) normalizeNodes() (map[string]bool, error) {
	seen := map[string]bool{}
	nodes := l.Nodes[:0]
	for _, n := range l.Nodes {
		n.ID = strings.ToLower(n.ID)
		n.Title = strings.TrimSpace(n.Title)
		if err := validNode(n); err != nil {
			return nil, err
		}
		if seen[n.ID] {
			continue
		}
		seen[n.ID] = true
		if !finite(n.X) || !finite(n.Y) {
			return nil, engine.InvalidCode("validation.architecture.diagram_node_position", "layout", "posizione del nodo fuori scala")
		}
		nodes = append(nodes, n)
	}
	l.Nodes = nodes
	return seen, nil
}

// normalizeNotes pulisce le annotazioni e assegna un id a quelle che ne sono prive.
func (l *DiagramLayout) normalizeNotes() error {
	for i := range l.Notes {
		nt := &l.Notes[i]
		nt.Text = strings.TrimSpace(nt.Text)
		if len(nt.Text) > 2000 {
			return engine.TooLong("layout", 2000, "annotazione troppo lunga (massimo 2000 caratteri)")
		}
		if !finite(nt.X) || !finite(nt.Y) || nt.W < 0 || nt.W > 2000 {
			return engine.InvalidCode("validation.architecture.diagram_note_position", "layout", "posizione dell'annotazione fuori scala")
		}
		if nt.ID == "" || len(nt.ID) > 40 {
			nt.ID = db.NewID()
		}
	}
	return nil
}

func finite(f float64) bool { return f > -1e6 && f < 1e6 }

// checkNodes verifica che i nodi esistano (al salvataggio, non alla lettura: un nodo
// cancellato dopo resta nel layout e risulta mancante).
func checkNodes(ctx context.Context, tx pgx.Tx, l *DiagramLayout) error {
	if l == nil || len(l.Nodes) == 0 {
		return nil
	}
	ids := l.catalogueIDs()
	if len(ids) == 0 {
		return nil
	}
	found, err := archsql.New(tx).CountLiveElements(ctx, ids)
	if err != nil {
		return err
	}
	if int(found) != len(ids) {
		return engine.NotFound("layout", "", "%d nodi del diagramma non esistono", len(ids)-int(found))
	}
	return nil
}

// CreateDiagram salva un diagramma libero (tipo «dependency» se non indicato); serve PermWrite e il nome. I diagrammi C4 non si
// disegnano a mano: si generano dal modello.
func (s *Service) CreateDiagram(ctx context.Context, tx pgx.Tx, actor engine.Actor, in DiagramInput) (*DiagramView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if in.Name == nil {
		return nil, engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	if in.Kind == nil {
		k := "dependency"
		in.Kind = &k
	}
	if in.Layout == nil {
		in.Layout = &DiagramLayout{Nodes: []DiagramNode{}, Notes: []DiagramNote{}}
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if isC4Kind(*in.Kind) != (in.Layout.C4 != nil) {
		return nil, errC4Generate()
	}
	if err := checkNodes(ctx, tx, in.Layout); err != nil {
		return nil, err
	}
	layout, _ := json.Marshal(in.Layout)
	id := db.NewID()
	if err := archsql.New(tx).InsertDiagram(ctx, archsql.InsertDiagramParams{ID: id, Name: *in.Name, Kind: *in.Kind,
		Description: sqlval.Deref(in.Description), Layout: layout, MemberID: optionalNonBlank(actor.MemberID), SpaceKey: SpaceKey}); err != nil {
		return nil, err
	}
	if err := s.auditEA(ctx, tx, actor, "diagram.create", "diagram", id, struct {
		Nodes int `json:"nodes"`
	}{len(in.Layout.Nodes)}); err != nil {
		return nil, err
	}
	if in.Ref != "" {
		return s.ActOnDiagram(ctx, tx, actor, id, DiagramAction{Action: "link", Version: 1, Ref: in.Ref})
	}
	return s.DiagramView(ctx, tx, actor, id)
}

// UpdateDiagram modifica un diagramma e archivia la revisione precedente; serve PermWrite. ErrConflict se Version non è quella
// corrente. Un diagramma libero non diventa C4 e viceversa.
func (s *Service) UpdateDiagram(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in DiagramInput) (*DiagramView, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	if err := checkNodes(ctx, tx, in.Layout); err != nil {
		return nil, err
	}
	q := archsql.New(tx)
	cur, err := q.LockDiagramVersionKind(ctx, id)
	version, kind := int(cur.Version), cur.Kind
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if in.Version != version {
		return nil, engine.ErrConflict
	}
	// Un diagramma libero non diventa C4 cambiando il tipo: il C4 si genera dall'elemento.
	if (in.Kind != nil && *in.Kind != kind && (isC4Kind(*in.Kind) || isC4Kind(kind))) || (in.Layout != nil && (in.Layout.C4 != nil) != isC4Kind(kind)) {
		return nil, errC4Generate()
	}
	if err = q.ArchiveDiagramRevision(ctx, id); err != nil {
		return nil, err
	}
	var layout []byte
	if in.Layout != nil {
		layout, _ = json.Marshal(in.Layout)
	}
	if err := q.UpdateDiagram(ctx, archsql.UpdateDiagramParams{ID: id, Name: in.Name, Kind: in.Kind, Description: in.Description,
		Layout: layout, MemberID: optionalNonBlank(actor.MemberID)}); err != nil {
		return nil, err
	}
	if err := s.auditEA(ctx, tx, actor, "diagram.update", "diagram", id, nil); err != nil {
		return nil, err
	}
	return s.DiagramView(ctx, tx, actor, id)
}

// DeleteDiagram elimina un diagramma; serve PermWrite, ErrNotFound se non esiste.
func (s *Service) DeleteDiagram(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string) error {
	if !actor.Has(PermWrite) {
		return engine.ErrForbidden
	}
	if !uuidRe.MatchString(id) {
		return engine.ErrNotFound
	}
	deleted, err := archsql.New(tx).DeleteDiagram(ctx, id)
	if err != nil {
		return err
	}
	if deleted == 0 {
		return engine.ErrNotFound
	}
	return s.auditEA(ctx, tx, actor, "diagram.delete", "diagram", id, nil)
}
