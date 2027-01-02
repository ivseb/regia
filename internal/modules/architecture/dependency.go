package architecture

// Tipi di relazione dell'architettura e relazioni con attributi:
// chiama API, legge dati da, invia eventi a, usa, più quelli aggiunti dal tenant.
// Ogni relazione rispetta i tipi ammessi (source_type_ids / target_type_ids) e lo schema
// degli attributi del suo tipo (attrs_schema).

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/architecture/internal/archsql"
	"regia/internal/platform/db"
)

// AttrField è un attributo che un tipo di relazione chiede su ogni relazione; Kind è text, enum, number o bool e per enum Values elenca i valori ammessi.
type AttrField struct {
	Key    string   `json:"key"`
	Name   string   `json:"name"`
	Kind   string   `json:"kind"` // text | enum | number | bool
	Values []string `json:"values,omitempty"`
}

// AttrSchema è l'elenco degli attributi richiesti da un tipo di relazione.
type AttrSchema struct {
	Fields []AttrField `json:"fields"`
}

// RelationType è un tipo di relazione del catalogo, con i nomi nei due versi, la categoria (dipendenza, capability, composizione),
// la direzione dell'impatto e i tipi di elemento ammessi alle estremità (vuoti = qualunque).
// System segna quelli di serie; Count è il numero di relazioni che lo usano.
type RelationType struct {
	ID              string      `json:"id"`
	Key             string      `json:"key"`
	OutwardName     string      `json:"outward_name"`
	InwardName      string      `json:"inward_name"`
	Category        string      `json:"category"`
	ImpactDirection string      `json:"impact_direction"`
	SourceTypes     []string    `json:"source_types"` // null = qualunque tipo
	TargetTypes     []string    `json:"target_types"`
	Schema          *AttrSchema `json:"attrs_schema"`
	System          bool        `json:"system"`
	Archived        bool        `json:"archived"`
	Count           int         `json:"relations"`

	sourceIDs, targetIDs []string
}

// relationTypeRow è la riga di un tipo di relazione, uguale per l'elenco e per la ricerca per chiave.
type relationTypeRow = archsql.ListRelationTypesRow

func relationTypesFromRows[R archsql.ListRelationTypesRow | archsql.RelationTypeByKeyOrNameRow](ctx context.Context, tx pgx.Tx, rows []R) ([]RelationType, error) {
	list := make([]RelationType, len(rows))
	for i, raw := range rows {
		r := relationTypeRow(raw)
		t := RelationType{ID: r.ID, Key: r.Key, OutwardName: r.OutwardName, InwardName: r.InwardName, Category: r.Category,
			ImpactDirection: r.ImpactDirection, sourceIDs: r.SourceTypeIds, targetIDs: r.TargetTypeIds, System: r.IsSystem, Archived: r.Archived, Count: int(r.Relations)}
		if len(r.AttrsSchema) > 0 {
			t.Schema = &AttrSchema{}
			if err := json.Unmarshal(r.AttrsSchema, t.Schema); err != nil {
				return nil, err
			}
		}
		list[i] = t
	}
	var err error
	for i := range list {
		if list[i].SourceTypes, err = typeKeys(ctx, tx, list[i].sourceIDs); err != nil {
			return nil, err
		}
		if list[i].TargetTypes, err = typeKeys(ctx, tx, list[i].targetIDs); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// RelationTypes elenca i tipi gestiti dall'architettura (categoria impostata).
func (s *Service) RelationTypes(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]RelationType, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	rows, err := archsql.New(tx).ListRelationTypes(ctx)
	if err != nil {
		return nil, err
	}
	return relationTypesFromRows(ctx, tx, rows)
}

// relationType trova un tipo per chiave oppure per nome diretto ("chiama le API di") tra i
// tipi dell'architettura, limitandosi a una categoria se indicata.
func relationType(ctx context.Context, tx pgx.Tx, key string, category ...string) (*RelationType, error) {
	cat := ""
	if len(category) > 0 {
		cat = category[0]
	}
	rows, err := archsql.New(tx).RelationTypeByKeyOrName(ctx, archsql.RelationTypeByKeyOrNameParams{Key: strings.TrimSpace(key), Category: cat})
	if err != nil {
		return nil, err
	}
	list, err := relationTypesFromRows(ctx, tx, rows)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	return &list[0], nil
}

// RelationTypeInput è la creazione o la modifica di un tipo di relazione. Key serve solo alla creazione; in modifica un campo nil resta invariato.
// Un elenco di tipi vuoto o nullo significa «qualunque tipo»; ImpactDirection è forward, reverse o none.
type RelationTypeInput struct {
	Key             string      `json:"key"`
	OutwardName     *string     `json:"outward_name"`
	InwardName      *string     `json:"inward_name"`
	Category        *string     `json:"category"`
	ImpactDirection *string     `json:"impact_direction"`
	SourceTypes     *[]string   `json:"source_types"` // [] o null = qualunque tipo
	TargetTypes     *[]string   `json:"target_types"`
	Schema          *AttrSchema `json:"attrs_schema"`
	Archived        *bool       `json:"archived"`
}

var categories = map[string]bool{catDependency: true, catCapability: true, catComposition: true}
var directions = map[string]bool{"forward": true, "reverse": true, "none": true}
var attrKinds = map[string]bool{"text": true, "enum": true, "number": true, "bool": true}

func (in *RelationTypeInput) validate() error {
	for name, p := range map[string]*string{"outward_name": in.OutwardName, "inward_name": in.InwardName} {
		if p != nil {
			v := strings.TrimSpace(*p)
			if v == "" || len(v) > 80 {
				return engine.TooLong(name, 80, "nome obbligatorio, massimo 80 caratteri")
			}
			*p = v
		}
	}
	if in.Category != nil && !categories[*in.Category] {
		return engine.InvalidValue("category", "categoria non ammessa (dependency, capability, composition)")
	}
	if in.ImpactDirection != nil && !directions[*in.ImpactDirection] {
		return engine.InvalidValue("impact_direction", "verso non ammesso (forward, reverse, none)")
	}
	if in.Schema != nil {
		if len(in.Schema.Fields) > 20 {
			return engine.InvalidCode("validation.architecture.attrs_too_many", "attrs_schema", "al massimo 20 attributi")
		}
		seen := map[string]bool{}
		for i, f := range in.Schema.Fields {
			if !typeKeyRe.MatchString(f.Key) || seen[f.Key] {
				return engine.InvalidValue("attrs_schema", "attributo %d: chiave %q non valida o ripetuta", i+1, f.Key)
			}
			seen[f.Key] = true
			if strings.TrimSpace(f.Name) == "" || len(f.Name) > 80 {
				return engine.TooLong("attrs_schema", 80, "attributo %q: nome obbligatorio (massimo 80 caratteri)", f.Key)
			}
			if !attrKinds[f.Kind] {
				return engine.InvalidValue("attrs_schema", "attributo %q: tipo %q non ammesso (text, enum, number, bool)", f.Key, f.Kind)
			}
			if f.Kind == "enum" && len(f.Values) == 0 {
				return engine.InvalidParams("validation.architecture.attr_list_values", "attrs_schema", map[string]any{"key": f.Key}, "attributo %q: un elenco ha bisogno dei valori", f.Key)
			}
			if len(f.Values) > 100 {
				return engine.InvalidParams("validation.architecture.attr_values_max", "attrs_schema", map[string]any{"key": f.Key}, "attributo %q: al massimo 100 valori", f.Key)
			}
		}
	}
	return nil
}

// typeIDs traduce le chiavi dei tipi di elemento nei loro identificativi (nil se non ce ne sono).
func typeIDs(ctx context.Context, tx pgx.Tx, field string, keys *[]string) ([]string, error) {
	if keys == nil || len(*keys) == 0 {
		return nil, nil
	}
	rows, err := archsql.New(tx).ElementTypeIDsByKey(ctx, *keys)
	if err != nil {
		return nil, err
	}
	found := make(map[string]string, len(rows))
	for _, r := range rows {
		found[r.Key] = r.ID
	}
	ids := []string{}
	for _, k := range *keys {
		v, ok := found[k]
		if !ok {
			return nil, engine.NotFound(field, "type", "tipo di elemento %q inesistente", k)
		}
		ids = append(ids, v)
	}
	return ids, nil
}

// relationTypeAudit è il contenuto della traccia di un tipo di relazione.
type relationTypeAudit struct {
	Key string `json:"key"`
}

// schemaJSON serializza lo schema degli attributi (nil se non c'è).
func schemaJSON(schema *AttrSchema) []byte {
	if schema == nil {
		return nil
	}
	b, _ := json.Marshal(schema)
	return b
}

// CreateRelationType crea un tipo di relazione personalizzato; serve PermWrite. La chiave è in minuscole, cifre e «_», e
// servono sia il nome diretto sia quello inverso.
func (s *Service) CreateRelationType(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RelationTypeInput) (*RelationType, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if !typeKeyRe.MatchString(in.Key) {
		return nil, engine.Required("key", "chiave obbligatoria: minuscole, cifre e _, inizia con una lettera")
	}
	if in.OutwardName == nil || in.InwardName == nil {
		return nil, engine.Required("outward_name", "servono il nome diretto e quello inverso")
	}
	if in.Category == nil {
		c := catDependency
		in.Category = &c
	}
	if in.ImpactDirection == nil {
		d := "forward"
		in.ImpactDirection = &d
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	src, err := typeIDs(ctx, tx, "source_types", in.SourceTypes)
	if err != nil {
		return nil, err
	}
	tgt, err := typeIDs(ctx, tx, "target_types", in.TargetTypes)
	if err != nil {
		return nil, err
	}
	created, err := archsql.New(tx).CreateRelationTypeFull(ctx, archsql.CreateRelationTypeFullParams{ID: db.NewID(), Key: in.Key,
		OutwardName: *in.OutwardName, InwardName: *in.InwardName, SourceIds: src, TargetIds: tgt, Schema: schemaJSON(in.Schema),
		Direction: *in.ImpactDirection, Category: in.Category})
	if err != nil {
		return nil, err
	}
	if created == 0 {
		return nil, engine.Duplicate("key", "esiste già un tipo di relazione %q", in.Key)
	}
	if err := s.auditEA(ctx, tx, actor, "relation_type.create", "relation_type", "", relationTypeAudit{in.Key}); err != nil {
		return nil, err
	}
	return relationType(ctx, tx, in.Key)
}

// UpdateRelationType modifica un tipo di relazione per chiave; serve PermWrite. ErrNotFound se non esiste.
func (s *Service) UpdateRelationType(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, in RelationTypeInput) (*RelationType, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	if err := in.validate(); err != nil {
		return nil, err
	}
	rt, err := relationType(ctx, tx, key)
	if err != nil {
		return nil, err
	}
	if rt == nil || rt.Key != key || rt.Category == "" {
		return nil, engine.ErrNotFound
	}
	src, tgt := rt.sourceIDs, rt.targetIDs
	if in.SourceTypes != nil {
		if src, err = typeIDs(ctx, tx, "source_types", in.SourceTypes); err != nil {
			return nil, err
		}
	}
	if in.TargetTypes != nil {
		if tgt, err = typeIDs(ctx, tx, "target_types", in.TargetTypes); err != nil {
			return nil, err
		}
	}
	// I tipi ammessi non possono escludere relazioni già presenti.
	q := archsql.New(tx)
	bad, err := q.CountRelationsOutsideTypes(ctx, archsql.CountRelationsOutsideTypesParams{TypeID: rt.ID, SourceIds: src, TargetIds: tgt})
	if err != nil {
		return nil, err
	}
	if bad > 0 {
		return nil, engine.InvalidParams("validation.architecture.relations_violate_types", "source_types", map[string]any{"count": bad}, "%d relazioni esistenti non rispetterebbero i tipi ammessi", bad)
	}
	if err := q.UpdateRelationType(ctx, archsql.UpdateRelationTypeParams{ID: rt.ID, OutwardName: in.OutwardName, InwardName: in.InwardName,
		Category: in.Category, Direction: in.ImpactDirection, SourceIds: src, TargetIds: tgt, Schema: schemaJSON(in.Schema), Archived: in.Archived}); err != nil {
		return nil, err
	}
	if err := s.auditEA(ctx, tx, actor, "relation_type.update", "relation_type", rt.ID, relationTypeAudit{rt.Key}); err != nil {
		return nil, err
	}
	return relationType(ctx, tx, key)
}

// ---------------------------------------------------------------------------
// Relazioni

// Relation è un legame tra due elementi del catalogo, con chiavi, nomi e tipi di entrambe le estremità e gli attributi previsti dal suo tipo.
// SourceParent e TargetParent danno la chiave del padre di un'estremità che non è del catalogo (work package, impatto), per distinguerla da un'applicazione omonima.
type Relation struct {
	ID         string  `json:"id"`
	Type       string  `json:"type"`
	TypeName   string  `json:"type_name"`
	Category   string  `json:"category"`
	SourceID   string  `json:"source_id"`
	SourceKey  string  `json:"source_key"`
	SourceName string  `json:"source_name"`
	SourceType string  `json:"source_type"`
	SourceCode *string `json:"source_code"`
	TargetID   string  `json:"target_id"`
	TargetKey  string  `json:"target_key"`
	TargetName string  `json:"target_name"`
	TargetType string  `json:"target_type"`
	TargetCode *string `json:"target_code"`
	// Chiave del padre di un'estremità che non è dell'architettura (il work package del
	// progetto PRJ-3, l'impatto della richiesta DEM-3): così l'elenco delle dipendenze dice di
	// quale oggetto si tratta anche quando il titolo ripete il nome di un'applicazione.
	SourceParent *string        `json:"source_parent_key"`
	TargetParent *string        `json:"target_parent_key"`
	Attrs        map[string]any `json:"attrs"`
	CreatedAt    time.Time      `json:"created_at"`
}

// relationRow è la riga di una relazione, uguale per l'elenco, la lettura per identificativo e l'esportazione.
type relationRow = archsql.ListRelationsRow

func relationsFromRows[R archsql.ListRelationsRow | archsql.RelationByIDRow | archsql.ExportDependenciesRow](rows []R) ([]Relation, error) {
	out := make([]Relation, len(rows))
	for i, raw := range rows {
		r := relationRow(raw)
		x := Relation{ID: r.ID, Type: r.TypeKey, TypeName: r.TypeName, Category: r.Category,
			SourceID: r.SourceID, SourceKey: r.SourceKey, SourceName: r.SourceName, SourceType: r.SourceType, SourceCode: r.SourceCode,
			TargetID: r.TargetID, TargetKey: r.TargetKey, TargetName: r.TargetName, TargetType: r.TargetType, TargetCode: r.TargetCode,
			SourceParent: r.SourceParent, TargetParent: r.TargetParent, CreatedAt: r.CreatedAt}
		// Gli attributi dipendono dallo schema del tipo di relazione: restano una mappa.
		if len(r.Attrs) > 0 {
			if err := json.Unmarshal(r.Attrs, &x.Attrs); err != nil {
				return nil, err
			}
		}
		if x.Attrs == nil {
			x.Attrs = map[string]any{}
		}
		out[i] = x
	}
	return out, nil
}

// Relations elenca le relazioni di una categoria (vuota = tutte quelle dell'architettura),
// eventualmente di un solo elemento (in entrambi i versi).
func (s *Service) Relations(ctx context.Context, tx pgx.Tx, actor engine.Actor, category, elementRef string) ([]Relation, error) {
	return s.RelationsPage(ctx, tx, actor, RelationQuery{Category: category, Element: elementRef, Limit: 5000})
}

// RelationQuery dice quali relazioni leggere; un campo vuoto non filtra.
type RelationQuery struct {
	Category string
	Element  string // id o chiave: le relazioni che partono da lì o ci arrivano
	Text     string
	// Scope divide fra relazioni di sola architettura («architecture»: applicazioni, asset logici e capability da
	// tutte e due le parti) e quelle che toccano oggetti di lavoro («work»).
	Scope         string
	Limit, Offset int
}

// RelationsPage è Relations con i filtri e la paginazione; serve il permesso di lettura del catalogo.
// Un elemento inesistente dà ErrNotFound.
func (s *Service) RelationsPage(ctx context.Context, tx pgx.Tx, actor engine.Actor, f RelationQuery) ([]Relation, error) {
	if !canRead(actor) {
		return nil, engine.ErrForbidden
	}
	elementID := ""
	if f.Element != "" {
		n, err := resolveNode(ctx, tx, f.Element, nil)
		if err != nil || n == nil {
			return nil, firstErr(err, engine.ErrNotFound)
		}
		elementID = n.ID
	}
	rows, err := archsql.New(tx).ListRelations(ctx, archsql.ListRelationsParams{Category: f.Category, ElementID: elementID, Filter: f.Text,
		Scope: f.Scope, RowLimit: int64(f.Limit), RowOffset: int64(f.Offset)})
	if err != nil {
		return nil, err
	}
	return relationsFromRows(rows)
}

func relationByID(ctx context.Context, tx pgx.Tx, id string) (*Relation, error) {
	if !uuidRe.MatchString(id) {
		return nil, engine.ErrNotFound
	}
	rows, err := archsql.New(tx).RelationByID(ctx, id)
	if err != nil {
		return nil, err
	}
	list, err := relationsFromRows(rows)
	if err != nil {
		return nil, err
	}
	if len(list) == 0 {
		return nil, engine.ErrNotFound
	}
	return &list[0], nil
}

// RelationInput è la creazione di una relazione: Type è la chiave del tipo, Source e Target si indicano per id, chiave, codice o nome,
// Attrs sono gli attributi del tipo.
type RelationInput struct {
	Type   string         `json:"type"`
	Source string         `json:"source"` // id, chiave, codice o nome
	Target string         `json:"target"`
	Attrs  map[string]any `json:"attrs"`
}

// CreateRelation crea una relazione tra due elementi controllando tipo, estremi e attributi; serve PermWrite.
// Un tipo archiviato è rifiutato.
func (s *Service) CreateRelation(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RelationInput) (*Relation, error) {
	if !actor.Has(PermWrite) {
		return nil, engine.ErrForbidden
	}
	id, err := s.createRelation(ctx, tx, actor, in, false)
	if err != nil {
		return nil, err
	}
	return relationByID(ctx, tx, id)
}

// createRelation valida tipo, estremi e attributi e crea la relazione. Con idempotent
// una relazione già presente non è un errore (e i suoi attributi restano).
func (s *Service) createRelation(ctx context.Context, tx pgx.Tx, actor engine.Actor, in RelationInput, idempotent bool) (string, error) {
	rt, err := relationType(ctx, tx, in.Type)
	if err != nil {
		return "", err
	}
	if rt == nil || rt.Category == "" {
		return "", engine.NotFound("type", "type", "tipo di relazione %q inesistente", in.Type)
	}
	if rt.Archived {
		return "", engine.InvalidParams("validation.architecture.relation_type_archived", "type", map[string]any{"name": rt.OutwardName}, "il tipo di relazione %q è archiviato", rt.OutwardName)
	}
	src, err := resolveNode(ctx, tx, in.Source, nil)
	if err != nil {
		return "", err
	}
	if src == nil {
		return "", engine.NotFound("source", "element", "elemento di origine %q inesistente", in.Source)
	}
	tgt, err := resolveNode(ctx, tx, in.Target, nil)
	if err != nil {
		return "", err
	}
	if tgt == nil {
		return "", engine.NotFound("target", "element", "elemento di destinazione %q inesistente", in.Target)
	}
	if src.ID == tgt.ID {
		return "", engine.InvalidCode("validation.architecture.link_self", "target", "un elemento non può essere collegato a sé stesso")
	}
	if err := checkEnd(ctx, tx, "source", rt, rt.sourceIDs, src); err != nil {
		return "", err
	}
	if err := checkEnd(ctx, tx, "target", rt, rt.targetIDs, tgt); err != nil {
		return "", err
	}
	attrs, err := cleanAttrs(rt.Schema, in.Attrs)
	if err != nil {
		return "", err
	}
	id := db.NewID()
	attrsJSON, err := json.Marshal(attrs)
	if err != nil {
		return "", err
	}
	q := archsql.New(tx)
	created, err := q.InsertRelation(ctx, archsql.InsertRelationParams{ID: id, TypeID: rt.ID, SourceID: src.ID, TargetID: tgt.ID,
		Attrs: attrsJSON, MemberID: optionalNonBlank(actor.MemberID)})
	if err != nil {
		return "", err
	}
	if created == 0 {
		if !idempotent {
			return "", engine.Duplicate("target", "%s %s %s: relazione già presente", src.Title, rt.OutwardName, tgt.Title)
		}
		return q.RelationBetween(ctx, archsql.RelationBetweenParams{TypeID: rt.ID, SourceID: src.ID, TargetID: tgt.ID})
	}
	if err := engine.AddActivity(ctx, tx, src.ID, actor.MemberID, "relation", rt.Key, struct {
		Target string `json:"target"`
	}{tgt.ID}, nil); err != nil {
		return "", err
	}
	if err := engine.AddActivity(ctx, tx, tgt.ID, actor.MemberID, "relation", rt.Key+".inverse", struct {
		Source string `json:"source"`
	}{src.ID}, nil); err != nil {
		return "", err
	}
	return id, s.auditEA(ctx, tx, actor, "relation.create", "relation", id, struct {
		Type   string `json:"type"`
		Source string `json:"source"`
		Target string `json:"target"`
	}{rt.Key, src.ID, tgt.ID})
}

func checkEnd(ctx context.Context, tx pgx.Tx, field string, rt *RelationType, allowed []string, n *nodeRef) error {
	if allowed == nil || slices.Contains(allowed, n.TypeID) {
		return nil
	}
	names, err := typeNames(ctx, tx, allowed)
	if err != nil {
		return err
	}
	verso := "come origine"
	if field == "target" {
		verso = "come destinazione"
	}
	return engine.InvalidParams("validation.architecture.relation_type_not_allowed", field, map[string]any{"name": rt.OutwardName, "side": verso, "type": n.TypeName, "allowed": strings.Join(names, ", ")}, "«%s» non ammette %s il tipo %s (ammessi: %s)", rt.OutwardName, verso, n.TypeName, strings.Join(names, ", "))
}

func typeNames(ctx context.Context, tx pgx.Tx, ids []string) ([]string, error) {
	return archsql.New(tx).ElementTypeNames(ctx, ids)
}
