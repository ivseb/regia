package architecture

// Diagrammi C4 (modello pubblico di Simon Brown): contesto di sistema, container e componenti,
// generati dal grafo. Il diagramma salva solo la specifica (livello, elemento radice, attori,
// nodi nascosti) e le posizioni scelte dall'utente: nodi, tecnologie ed archi si calcolano a
// ogni apertura, quindi il diagramma segue i dati.
//
//	contesto   (applicazione o asset logico): il sistema al centro, i sistemi con cui scambia
//	           dati (relazioni di dipendenza) e gli attori.
//	container  (applicazione): l'applicazione, i suoi servizi DevSecOps, i database (tecnologie
//	           di categoria database) e gli asset logici di cui fa parte.
//	componenti (asset logico): i moduli, cioè le applicazioni che lo compongono, con le
//	           dipendenze tra loro e con i sistemi esterni.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/db"
)

const (
	C4Context   = "c4_context"
	C4Container = "c4_container"
	C4Component = "c4_component"
)

var c4Levels = map[string]string{"context": C4Context, "container": C4Container, "component": C4Component}

// C4Actor è una persona o un ruolo che usa il sistema. Se MemberID c'è, il nome segue il membro.
type C4Actor struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"` // person | role
	Description string  `json:"description,omitempty"`
	MemberID    *string `json:"member_id,omitempty"`
	Label       string  `json:"label,omitempty"` // etichetta della freccia (default "Usa")
}

// C4Spec è la parte salvata di un diagramma C4.
type C4Spec struct {
	Level  string    `json:"level"` // context | container | component
	RootID string    `json:"root_id"`
	Actors []C4Actor `json:"actors"`
	// Hidden: chiavi dei nodi che l'utente ha tolto dalla vista.
	Hidden []string `json:"hidden,omitempty"`
}

// C4Node è un riquadro del diagramma.
type C4Node struct {
	// ID è la chiave stabile: "e:<elemento>", "s:<servizio>", "t:<tecnologia>", "a:<attore>".
	ID string `json:"id"`
	// Kind: person | system | external | container | database | component | asset.
	Kind        string  `json:"kind"`
	Name        string  `json:"name"`
	TypeLabel   string  `json:"type_label"`
	Tech        string  `json:"tech,omitempty"`
	Description string  `json:"description,omitempty"`
	ElementID   *string `json:"element_id,omitempty"`
	Key         *string `json:"key,omitempty"`
	Criticality *string `json:"criticality,omitempty"`
	// Inside: il riquadro sta dentro il confine del sistema (container e componenti).
	Inside bool `json:"inside,omitempty"`
}

// C4Edge è una freccia etichettata.
type C4Edge struct {
	ID       string `json:"id"`
	Source   string `json:"source"`
	Target   string `json:"target"`
	Label    string `json:"label"`
	Protocol string `json:"protocol,omitempty"`
	Data     string `json:"data,omitempty"`
}

// C4Sources riassume cosa il calcolo ha davvero trovato nel catalogo per questa radice e questo
// livello: serve a dire all'utente da dove vengono i riquadri e cosa manca se il diagramma è povero.
type C4Sources struct {
	// Dependencies: relazioni di dipendenza che toccano il sistema (o i suoi moduli).
	Dependencies int `json:"dependencies"`
	// Technologies: tecnologie non database assegnate (all'applicazione, o ai moduli dell'asset).
	Technologies int `json:"technologies"`
	// Databases: tecnologie di categoria database.
	Databases int `json:"databases"`
	// Services: servizi DevSecOps dell'applicazione (solo container).
	Services int `json:"services"`
	// Modules: applicazioni che compongono l'asset (solo componenti).
	Modules int `json:"modules"`
	// Assets: asset logici di cui l'applicazione fa parte (solo container).
	Assets int `json:"assets"`
}

// C4Model è il diagramma calcolato.
type C4Model struct {
	Level    string   `json:"level"`
	RootID   string   `json:"root_id"`
	RootName string   `json:"root_name"`
	Nodes    []C4Node `json:"nodes"`
	Edges    []C4Edge `json:"edges"`
	// Boundary: nome del confine del sistema (container e componenti).
	Boundary string    `json:"boundary,omitempty"`
	Missing  bool      `json:"missing,omitempty"`
	Sources  C4Sources `json:"sources"`
}

var dbCategoryRe = regexp.MustCompile(`(?i)(database|dbms|\bdb\b|base dati|banca dati|datastore)`)

type c4Rel struct {
	id, typeKey, typeName, inName string
	src, tgt                      string
	attrs                         map[string]any
}

func attrStr(a map[string]any, k string) string {
	if v, ok := a[k].(string); ok {
		return v
	}
	return ""
}

// c4Relations: le relazioni EA della categoria data che toccano uno degli id.
func c4Relations(ctx context.Context, tx pgx.Tx, ids []string, categories ...string) ([]c4Rel, error) {
	rows, err := archsql.New(tx).C4Relations(ctx, archsql.C4RelationsParams{Ids: ids, Categories: categories})
	if err != nil {
		return nil, err
	}
	var out []c4Rel
	for _, r := range rows {
		x := c4Rel{id: r.ID, typeKey: r.Key, typeName: r.OutwardName, inName: r.InwardName, src: r.SourceID, tgt: r.TargetID}
		// Gli attributi dipendono dallo schema del tipo di relazione: restano una mappa.
		if len(r.Attrs) > 0 {
			if err := json.Unmarshal(r.Attrs, &x.attrs); err != nil {
				return nil, err
			}
		}
		out = append(out, x)
	}
	return out, nil
}

func critPtr(n Node) *string { return n.Criticality }

// appTech: le tecnologie delle applicazioni, separate in database e altre.
func appTech(ctx context.Context, tx pgx.Tx, ids []string) (map[string][]string, map[string][][3]string, error) {
	rows, err := archsql.New(tx).TechnologiesOfApplications(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	techs := map[string][]string{}
	dbs := map[string][][3]string{} // app -> [id, name, version]
	for _, r := range rows {
		if dbCategoryRe.MatchString(r.Category) {
			dbs[r.ApplicationID] = append(dbs[r.ApplicationID], [3]string{r.ID, r.Name, r.Version})
		} else {
			techs[r.ApplicationID] = append(techs[r.ApplicationID], strings.TrimSpace(r.Name+" "+r.Version))
		}
	}
	return techs, dbs, nil
}

func techText(l []string) string {
	if len(l) > 3 {
		l = append(l[:3:3], fmt.Sprintf("+%d", len(l)-3))
	}
	return strings.Join(l, ", ")
}

// c4Builder tiene lo stato che i passi di c4Model si passano: nodi e archi
// accumulati in ordine di inserimento e i dati letti dal grafo.
type c4Builder struct {
	ctx          context.Context
	tx           pgx.Tx
	spec         *C4Spec
	m            *C4Model
	root         Node
	isAsset      bool
	rootKey      string
	hidden       map[string]bool
	nodes        map[string]*C4Node
	order        []string
	edgeSeen     map[string]*C4Edge
	edgeOrder    []string
	modules      []string
	inner        []string
	isInner      map[string]bool
	rels         []c4Rel
	neighbourIDs map[string]bool
	assetIDs     []string
	isAssetID    map[string]bool
	byID         map[string]Node
	techs        map[string][]string
	dbs          map[string][][3]string
}

// add inserisce un nodo salvo quelli nascosti o già presenti (restituisce l'esistente).
func (b *c4Builder) add(n C4Node) *C4Node {
	if b.hidden[n.ID] {
		return nil
	}
	if old, ok := b.nodes[n.ID]; ok {
		return old
	}
	b.nodes[n.ID] = &n
	b.order = append(b.order, n.ID)
	return b.nodes[n.ID]
}

// addEdge inserisce un arco tra nodi presenti, fondendo quelli uguali.
func (b *c4Builder) addEdge(id, src, tgt, label, protocol, data string) {
	if b.nodes[src] == nil || b.nodes[tgt] == nil || src == tgt {
		return
	}
	// Archi uguali (stessi estremi ed etichetta) si fondono: protocolli e dati si sommano.
	k := src + ">" + tgt + "|" + label
	if e := b.edgeSeen[k]; e != nil {
		e.Protocol = joinUniq(e.Protocol, protocol)
		e.Data = joinUniq(e.Data, data)
		return
	}
	e := &C4Edge{ID: id, Source: src, Target: tgt, Label: label, Protocol: protocol, Data: data}
	b.edgeSeen[k] = e
	b.edgeOrder = append(b.edgeOrder, k)
}

// element costruisce il nodo di un elemento EA con le sue tecnologie.
func (b *c4Builder) element(n Node, kind string, inside bool) C4Node {
	id := n.ID
	key := n.Key
	return C4Node{ID: "e:" + id, Kind: kind, Name: n.Name, TypeLabel: n.TypeName, Tech: techText(b.techs[id]),
		ElementID: &id, Key: &key, Criticality: critPtr(n), Inside: inside}
}

// loadModules legge i moduli (applicazioni) che compongono l'asset logico di partenza.
func (b *c4Builder) loadModules() error {
	if !b.isAsset {
		return nil
	}
	rels, err := c4Relations(b.ctx, b.tx, []string{b.root.ID}, catComposition)
	if err != nil {
		return err
	}
	for _, r := range rels {
		if r.src == b.root.ID {
			b.modules = append(b.modules, r.tgt)
		}
	}
	return nil
}

// loadDependencies legge le dipendenze del sistema e ne ricava i vicini esterni.
func (b *c4Builder) loadDependencies() error {
	b.inner = append([]string{b.root.ID}, b.modules...)
	rels, err := c4Relations(b.ctx, b.tx, b.inner, catDependency)
	if err != nil {
		return err
	}
	b.rels = rels
	b.m.Sources.Dependencies = len(rels)
	b.m.Sources.Modules = len(b.modules)
	b.isInner = map[string]bool{}
	for _, id := range b.inner {
		b.isInner[id] = true
	}
	// Vicini: gli altri estremi delle dipendenze, fuori dal sistema.
	b.neighbourIDs = map[string]bool{}
	for _, r := range rels {
		for _, id := range []string{r.src, r.tgt} {
			if !b.isInner[id] {
				b.neighbourIDs[id] = true
			}
		}
	}
	return nil
}

// loadParentAssets, per i container, trova gli asset che compongono l'applicazione.
func (b *c4Builder) loadParentAssets() error {
	if b.spec.Level != "container" || b.isAsset {
		return nil
	}
	comp, err := c4Relations(b.ctx, b.tx, []string{b.root.ID}, catComposition)
	if err != nil {
		return err
	}
	for _, r := range comp {
		if r.tgt == b.root.ID {
			b.assetIDs = append(b.assetIDs, r.src)
			b.neighbourIDs[r.src] = true
		}
	}
	return nil
}

// loadNodeData carica i nodi del sistema e dei vicini, con tecnologie e database.
func (b *c4Builder) loadNodeData() error {
	load := append([]string{}, b.inner...)
	for id := range b.neighbourIDs {
		load = append(load, id)
	}
	sort.Strings(load[len(b.inner):])
	g, err := loadGraph(b.ctx, b.tx, load)
	if err != nil {
		return err
	}
	b.byID = map[string]Node{}
	for _, n := range g.Nodes {
		b.byID[n.ID] = n
	}
	b.techs, b.dbs, err = appTech(b.ctx, b.tx, load)
	if err != nil {
		return err
	}
	b.isAssetID = map[string]bool{}
	for _, id := range b.assetIDs {
		b.isAssetID[id] = true
	}
	b.m.Sources.Assets = len(b.assetIDs)
	// Tecnologie e database: quelli dell'applicazione, o dei moduli quando si parte da un asset.
	for _, id := range b.inner {
		b.m.Sources.Technologies += len(b.techs[id])
		b.m.Sources.Databases += len(b.dbs[id])
	}
	return nil
}

// addLevelNodes aggiunge i nodi propri del livello richiesto (sistema, container, componenti).
func (b *c4Builder) addLevelNodes() error {
	switch b.spec.Level {
	case "context":
		b.add(b.element(b.root, "system", false))
	case "container":
		if b.isAsset {
			return engine.InvalidCode("validation.architecture.c4_container_from_app", "level", "il diagramma di container si genera da un'applicazione")
		}
		b.m.Boundary = b.root.Name
		n := b.element(b.root, "container", true)
		n.TypeLabel = "Container · " + b.root.TypeName
		b.add(n)
	case "component":
		if !b.isAsset {
			return engine.InvalidCode("validation.architecture.c4_component_from_asset", "level", "il diagramma di componenti si genera da un asset logico")
		}
		b.m.Boundary = b.root.Name
		for _, id := range b.modules {
			if n, ok := b.byID[id]; ok {
				c := b.element(n, "component", true)
				c.TypeLabel = "Componente · " + n.TypeName
				b.add(c)
			}
		}
	}
	return nil
}

// addNeighbours aggiunge i vicini esterni in ordine di nome.
func (b *c4Builder) addNeighbours() {
	var ids []string
	for id := range b.neighbourIDs {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return b.byID[ids[i]].Name < b.byID[ids[j]].Name })
	for _, id := range ids {
		n, ok := b.byID[id]
		if !ok {
			continue
		}
		if b.isAssetID[id] {
			c := b.element(n, "asset", false)
			b.add(c)
			continue
		}
		b.add(b.element(n, "external", false))
	}
}

// addDependencyEdges traduce le dipendenze in archi.
func (b *c4Builder) addDependencyEdges() {
	// target di una relazione: nel contesto di un asset e nei container la radice assorbe i moduli.
	target := func(id string) string {
		if b.spec.Level == "component" {
			return "e:" + id
		}
		if b.isInner[id] {
			return b.rootKey
		}
		return "e:" + id
	}
	for _, r := range b.rels {
		src, tgt := target(r.src), target(r.tgt)
		b.addEdge("r:"+r.id, src, tgt, r.typeName, attrStr(r.attrs, "protocol"), attrStr(r.attrs, "data"))
	}
}

// addContainerExtras aggiunge, nel livello container, asset, servizi e database dell'applicazione.
func (b *c4Builder) addContainerExtras() error {
	root := b.root
	comp, err := c4Relations(b.ctx, b.tx, []string{root.ID}, catComposition)
	if err != nil {
		return err
	}
	for _, r := range comp {
		if r.tgt == root.ID && b.isAssetID[r.src] {
			b.addEdge("r:"+r.id, "e:"+r.src, b.rootKey, r.typeName, "", "")
		}
	}
	// Servizi DevSecOps dell'applicazione.
	list, err := archsql.New(b.tx).ServicesOfApplication(b.ctx, root.ID)
	if err != nil {
		return err
	}
	b.m.Sources.Services = len(list)
	for _, v := range list {
		tech := v.Provider
		if v.Repository != "" {
			tech = strings.TrimSpace(v.Provider + " " + v.Repository)
		}
		if b.add(C4Node{ID: "s:" + v.ID, Kind: "container", Name: v.Name, TypeLabel: "Servizio", Tech: tech, Inside: true}) != nil {
			b.addEdge("s:"+v.ID, b.rootKey, "s:"+v.ID, "include", "", "")
		}
	}
	for _, d := range b.dbs[root.ID] {
		if b.add(C4Node{ID: "t:" + d[0], Kind: "database", Name: d[1], TypeLabel: "Database", Tech: d[2], Inside: true}) != nil {
			b.addEdge("d:"+d[0], b.rootKey, "t:"+d[0], "legge e scrive", "", "")
		}
	}
	if n := b.nodes[b.rootKey]; n != nil {
		n.Tech = techText(b.techs[root.ID])
	}
	return nil
}

// addComponentDatabases collega ai componenti i loro database.
func (b *c4Builder) addComponentDatabases() {
	for _, id := range b.modules {
		for _, d := range b.dbs[id] {
			if b.nodes["e:"+id] == nil {
				continue
			}
			if b.add(C4Node{ID: "t:" + d[0], Kind: "database", Name: d[1], TypeLabel: "Database", Tech: d[2], Inside: true}) != nil {
				b.addEdge("d:"+id+":"+d[0], "e:"+id, "t:"+d[0], "legge e scrive", "", "")
			}
		}
	}
}

// actorTargets sceglie i nodi verso cui puntano gli attori: la radice, o i componenti senza archi in ingresso.
func (b *c4Builder) actorTargets() []string {
	if b.spec.Level != "component" {
		return []string{b.rootKey}
	}
	var targets []string
	hasIn := map[string]bool{}
	for _, k := range b.edgeOrder {
		e := b.edgeSeen[k]
		if strings.HasPrefix(e.Source, "e:") && b.nodes[e.Source] != nil && b.nodes[e.Source].Kind == "component" {
			hasIn[e.Target] = true
		}
	}
	for _, id := range b.order {
		if b.nodes[id].Kind == "component" && !hasIn[id] {
			targets = append(targets, id)
		}
	}
	if len(targets) == 0 {
		for _, id := range b.order {
			if b.nodes[id].Kind == "component" {
				targets = append(targets, id)
				break
			}
		}
	}
	return targets
}

// addActors aggiunge gli attori (persone e ruoli configurati) con i loro archi.
func (b *c4Builder) addActors() {
	actorTargets := b.actorTargets()
	for _, a := range b.spec.Actors {
		name, desc := a.Name, a.Description
		if a.MemberID != nil {
			if dn, err := archsql.New(b.tx).MemberDisplayName(b.ctx, *a.MemberID); err == nil {
				name = dn
			}
		}
		kind := "person"
		tl := "Persona"
		if a.Kind == "role" {
			tl = "Ruolo"
		}
		n := C4Node{ID: "a:" + a.ID, Kind: kind, Name: name, TypeLabel: tl, Description: desc}
		if b.add(n) == nil {
			continue
		}
		label := a.Label
		if label == "" {
			label = "Usa"
		}
		for _, t := range actorTargets {
			b.addEdge("a:"+a.ID+">"+t, "a:"+a.ID, t, label, "", "")
		}
	}
}

// c4Model calcola il diagramma dalla specifica.
func (s *Service) c4Model(ctx context.Context, tx pgx.Tx, spec *C4Spec) (*C4Model, error) {
	m := &C4Model{Level: spec.Level, RootID: spec.RootID, Nodes: []C4Node{}, Edges: []C4Edge{}}
	g, err := loadGraph(ctx, tx, []string{spec.RootID})
	if err != nil {
		return nil, err
	}
	if len(g.Nodes) == 0 {
		m.Missing = true
		return m, nil
	}
	root := g.Nodes[0]
	m.RootName = root.Name
	b := &c4Builder{ctx: ctx, tx: tx, spec: spec, m: m, root: root, isAsset: root.Type == AssetType,
		rootKey: "e:" + root.ID, hidden: map[string]bool{}, nodes: map[string]*C4Node{},
		edgeSeen: map[string]*C4Edge{}}
	for _, h := range spec.Hidden {
		b.hidden[h] = true
	}
	for _, step := range []func() error{b.loadModules, b.loadDependencies, b.loadParentAssets, b.loadNodeData, b.addLevelNodes} {
		if err := step(); err != nil {
			return nil, err
		}
	}
	b.addNeighbours()
	b.addDependencyEdges()
	if spec.Level == "container" {
		if err := b.addContainerExtras(); err != nil {
			return nil, err
		}
	}
	if spec.Level == "component" {
		b.addComponentDatabases()
	}
	b.addActors()
	for _, id := range b.order {
		m.Nodes = append(m.Nodes, *b.nodes[id])
	}
	for _, k := range b.edgeOrder {
		m.Edges = append(m.Edges, *b.edgeSeen[k])
	}
	return m, nil
}

func joinUniq(a, b string) string {
	if b == "" {
		return a
	}
	if a == "" {
		return b
	}
	for _, p := range strings.Split(a, ", ") {
		if p == b {
			return a
		}
	}
	return a + ", " + b
}

// validateC4 normalizza la specifica salvata nel layout.
func validateC4(c *C4Spec) error {
	if _, ok := c4Levels[c.Level]; !ok {
		return engine.InvalidValue("layout", "livello C4 non ammesso (context, container, component)")
	}
	c.RootID = strings.ToLower(c.RootID)
	if !uuidRe.MatchString(c.RootID) {
		return engine.InvalidValue("layout", "elemento radice del diagramma C4 non valido")
	}
	if len(c.Actors) > 30 {
		return engine.InvalidCode("validation.architecture.c4_actors_max", "layout", "al massimo 30 attori")
	}
	seen := map[string]bool{}
	for i := range c.Actors {
		a := &c.Actors[i]
		a.Name, a.Description, a.Label = strings.TrimSpace(a.Name), strings.TrimSpace(a.Description), strings.TrimSpace(a.Label)
		if a.ID == "" || len(a.ID) > 40 || seen[a.ID] || strings.ContainsAny(a.ID, " |>") {
			a.ID = db.NewID()
		}
		seen[a.ID] = true
		if a.Kind != "role" {
			a.Kind = "person"
		}
		if a.MemberID != nil && !uuidRe.MatchString(*a.MemberID) {
			return engine.InvalidValue("layout", "membro dell'attore non valido")
		}
		if a.Name == "" || len(a.Name) > 120 || len(a.Description) > 300 || len(a.Label) > 80 {
			return engine.Required("layout", "attore: nome obbligatorio (120 caratteri), descrizione 300, etichetta 80")
		}
	}
	if len(c.Hidden) > 500 {
		return engine.InvalidCode("validation.architecture.c4_hidden_too_many", "layout", "troppi nodi nascosti")
	}
	if c.Actors == nil {
		c.Actors = []C4Actor{}
	}
	return nil
}

// C4Input chiede di generare un diagramma C4 da un'applicazione o da un asset logico.
type C4Input struct {
	RootID string `json:"root_id"`
	Level  string `json:"level"`
	Name   string `json:"name"`
}

// GenerateC4 crea il diagramma del livello richiesto per l'elemento, oppure restituisce
// quello già generato (stessa radice e livello): rigenerare non duplica.
func (s *Service) GenerateC4(ctx context.Context, tx pgx.Tx, actor engine.Actor, in C4Input) (*DiagramView, bool, error) {
	if !actor.Has(PermWrite) {
		return nil, false, engine.ErrForbidden
	}
	kind, ok := c4Levels[in.Level]
	in.RootID = strings.ToLower(in.RootID)
	if !ok || !uuidRe.MatchString(in.RootID) {
		return nil, false, engine.Required("level", "serve il livello (context, container, component) e l'elemento")
	}
	existing, err := archsql.New(tx).ExistingC4Diagram(ctx, archsql.ExistingC4DiagramParams{Kind: kind, RootID: in.RootID})
	if err == nil {
		v, err := s.DiagramView(ctx, tx, actor, existing)
		return v, true, err
	}
	if err != pgx.ErrNoRows {
		return nil, false, err
	}
	g, err := loadGraph(ctx, tx, []string{in.RootID})
	if err != nil {
		return nil, false, err
	}
	if len(g.Nodes) == 0 {
		return nil, false, engine.InvalidCode("validation.architecture.c4_root_invalid", "root_id", "l'elemento non è un'applicazione o un asset logico del grafo")
	}
	root := g.Nodes[0]
	if (in.Level == "container" && root.Type == AssetType) || (in.Level == "component" && root.Type != AssetType) {
		return nil, false, engine.InvalidParams("validation.architecture.c4_level_invalid", "level", map[string]any{"type": strings.ToLower(root.TypeName)}, "questo livello non vale per %s", strings.ToLower(root.TypeName))
	}
	spec := &C4Spec{Level: in.Level, RootID: in.RootID}
	if spec.Actors, err = seedActors(ctx, tx, in.RootID); err != nil {
		return nil, false, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = map[string]string{"context": "Contesto di sistema", "container": "Container", "component": "Componenti"}[in.Level] + " · " + root.Name
	}
	if len(name) > 200 {
		name = name[:200]
	}
	layout := DiagramLayout{Nodes: []DiagramNode{}, Notes: []DiagramNote{}, C4: spec}
	v, err := s.CreateDiagram(ctx, tx, actor, DiagramInput{Name: &name, Kind: &kind, Layout: &layout})
	return v, false, err
}

// seedActors propone un attore per ruolo di stakeholder dell'elemento; senza stakeholder, un
// attore generico. Il tenant li modifica dal diagramma.
func seedActors(ctx context.Context, tx pgx.Tx, id string) ([]C4Actor, error) {
	rows, err := archsql.New(tx).StakeholderActors(ctx, id)
	if err != nil {
		return nil, err
	}
	out := []C4Actor{}
	for _, r := range rows {
		out = append(out, C4Actor{ID: db.NewID(), Name: r.Name, Kind: "role", Description: r.Who, Label: "Usa"})
	}
	if len(out) == 0 {
		out = append(out, C4Actor{ID: db.NewID(), Name: "Utente", Kind: "person", Description: "Chi usa il sistema", Label: "Usa"})
	}
	return out, nil
}
