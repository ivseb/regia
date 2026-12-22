package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"regia/internal/engine/internal/elementsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Element è la vista di un elemento restituita dal motore.
type Element struct {
	ID            string         `json:"id"`
	Key           string         `json:"key"` // es. DEM-12; vuota per le bozze
	SpaceID       string         `json:"space_id"`
	SpaceKey      string         `json:"space_key"`
	TypeID        string         `json:"type_id"`
	TypeKey       string         `json:"type"`
	TypeName      string         `json:"type_name"`
	Number        *int64         `json:"number"`
	Title         string         `json:"title"`
	BodyText      string         `json:"body_text"`
	StateID       *string        `json:"state_id"`
	State         string         `json:"state"`
	StateCategory string         `json:"state_category"`
	AssigneeID    *string        `json:"assignee_id"`
	ReporterID    *string        `json:"reporter_id"`
	ParentID      *string        `json:"parent_id"`
	Fields        map[string]any `json:"fields"`
	Version       int            `json:"version"`
	CreatedAt     time.Time      `json:"created_at"`
	UpdatedAt     time.Time      `json:"updated_at"`
	ResolvedAt    *time.Time     `json:"resolved_at"`
	// ProcessVersionID: versione del processo su cui si trova l'elemento (nil = tipo senza processo).
	ProcessVersionID *string `json:"process_version_id"`
	// StartAt e DueAt: finestra pianificata (giorni interi), usata dal Gantt e dalla roadmap.
	StartAt *time.Time `json:"start_at"`
	DueAt   *time.Time `json:"due_at"`
	// Tags: etichette dell'elemento, solo nelle liste (la ricerca le aggiunge con AttachTags).
	Tags []Tag `json:"tags,omitempty"`
	// Confidential: l'elemento è una richiesta riservata o dipende da una (confidentiality.go).
	Confidential bool `json:"confidential,omitempty"`
	// UnitID: unità responsabile; gli incarichi su quell'unità (o su un'antenata) valgono qui.
	UnitID *string `json:"unit_id,omitempty"`
	// SharedWrite: le unità con cui l'elemento (o un suo contenitore) è condiviso a livello «collabora».
	SharedWrite []string `json:"-"`
}

// ElementColumns ed elementFrom compongono selectElement; la ricerca vi aggiunge la
// colonna del valore di ordinamento (query_plan.go).
const ElementColumns = `
	e.id, coalesce(e.ref, ''), s.id, s.key, t.id, t.key, t.name, e.number,
	       e.title, e.body_text, e.state_id, coalesce(o.name, ''), coalesce(o.category, ''),
	       e.assignee_id, e.reporter_id, e.parent_id, e.fields, e.version, e.created_at, e.updated_at, e.resolved_at, e.process_version_id, e.start_at, e.due_at,
	       e.confidential_root_id is not null, e.unit_id, e.shared_write::text[]`

const ElementFrom = `
	from elements e
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id`

const SelectElement = `select` + ElementColumns + ElementFrom

func ScanElement(row pgx.Row) (*Element, error) {
	return ScanElementWith(row)
}

// ScanElementWith legge le colonne di selectElement seguite da eventuali colonne extra.
func ScanElementWith(row pgx.Row, extra ...any) (*Element, error) {
	el := &Element{}
	var fields []byte
	dest := []any{&el.ID, &el.Key, &el.SpaceID, &el.SpaceKey, &el.TypeID, &el.TypeKey, &el.TypeName, &el.Number,
		&el.Title, &el.BodyText, &el.StateID, &el.State, &el.StateCategory,
		&el.AssigneeID, &el.ReporterID, &el.ParentID, &fields, &el.Version, &el.CreatedAt, &el.UpdatedAt, &el.ResolvedAt, &el.ProcessVersionID, &el.StartAt, &el.DueAt, &el.Confidential, &el.UnitID, &el.SharedWrite}
	if err := row.Scan(append(dest, extra...)...); err != nil {
		return nil, err
	}
	el.Fields = map[string]any{}
	if len(fields) > 0 {
		if err := json.Unmarshal(fields, &el.Fields); err != nil {
			return nil, err
		}
	}
	return el, nil
}

var KeyRe = regexp.MustCompile(`^([A-Z][A-Z0-9_]{0,19})-([1-9][0-9]{0,17})$`)
var UuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Get trova un elemento per chiave leggibile (DEM-12) o per id. Le bozze sono
// visibili solo al proprietario; gli elementi cancellati non si vedono.
//
// Le letture dell'elemento restano testuali: selectElement è un frammento condiviso, composto a runtime
// con filtri diversi da più file (ricerca, liste, blocchi per scrittura), e sqlc non lo esprime.
func (s *Service) Get(ctx context.Context, tx pgx.Tx, actor Actor, ref string) (*Element, error) {
	var row pgx.Row
	if KeyRe.MatchString(strings.ToUpper(ref)) {
		// Chiave di oggi o alias (una chiave di prima della rinumerazione, keys.go).
		row = tx.QueryRow(ctx, SelectElement+` where e.id = element_ref_id($1) and e.deleted_at is null`, ref)
	} else if UuidRe.MatchString(strings.ToLower(ref)) {
		// Senza membro (i job di sistema, es. le scadenze delle deroghe) non si vedono bozze.
		member := actor.MemberID
		if member == "" {
			member = "00000000-0000-0000-0000-000000000000"
		}
		row = tx.QueryRow(ctx, SelectElement+` where e.id = $1 and e.deleted_at is null
			and (not e.is_draft or e.draft_owner_id = $2)`, strings.ToLower(ref), member)
	} else if id := s.CatalogCodeID(ctx, tx, ref); id != "" {
		// Codice del catalogo di architettura (APP-MOB): vale come chiave dell'elemento.
		row = tx.QueryRow(ctx, SelectElement+` where e.id = $1 and e.deleted_at is null and not e.is_draft`, id)
	} else {
		return nil, ErrNotFound
	}
	el, err := ScanElement(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if ok, err := s.CanRead(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, s.readDenied(ctx, tx, actor, el)
	}
	return el, nil
}

var catalogCodeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{1,59}$`)

// CatalogCodeID trova l'elemento il cui codice di catalogo (applicazione o capability, es.
// APP-MOB) è quello indicato. Vuoto se non esiste. Il codice di catalogo è in evidenza nelle
// viste di architettura e vale in link e ricerca, come la chiave dell'elemento (ARC-8).
func (s *Service) CatalogCodeID(ctx context.Context, tx pgx.Tx, code string) string {
	code = strings.TrimSpace(code)
	if !catalogCodeRe.MatchString(code) {
		return ""
	}
	id, err := elementsql.New(tx).CatalogCodeElementID(ctx, code)
	if err != nil {
		return ""
	}
	return id
}

// CanRead: con element.read si legge tutto il tenant (la visibilità per gruppi
// arriverà con element_visibility); il richiedente del portale vede solo gli
// elementi in cui è segnalatore o stakeholder.
func (s *Service) CanRead(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (bool, error) {
	// Riservatezza della singola richiesta (confidentiality.go): vale prima di ogni altro permesso.
	if ok, err := s.confVisible(ctx, tx, actor, elementID); err != nil || !ok {
		return false, err
	}
	// Lettura per tipo (type_reads.go): rischi, incidenti e fornitori hanno un permesso proprio.
	if ok, err := s.TypeReadOK(ctx, tx, actor, elementID); err != nil || !ok {
		return false, err
	}
	// Accesso per spazio (space_access.go): uno spazio riservato decide da solo, un ruolo
	// sullo spazio concede la lettura anche senza element.read.
	if ok, decided, err := s.readBySpace(ctx, tx, actor, elementID); err != nil || decided {
		return ok, err
	}
	if actor.Has("element.read") {
		return true, nil
	}
	if ok, err := s.readByUnit(ctx, tx, actor, elementID); err != nil || ok {
		return ok, err
	}
	return elementsql.New(tx).IsElementParticipant(ctx, elementsql.IsElementParticipantParams{ElementID: elementID, MemberID: actor.MemberID})
}

// CreateInput descrive un nuovo elemento.
type CreateInput struct {
	SpaceKey   string
	TypeKey    string
	Title      string
	BodyText   string
	Fields     map[string]any
	AssigneeID string
	ParentID   string
	// DeferStart: il modulo scrive prima i suoi dati e poi chiama StartProcess, così la
	// scelta del processo e le regole di creazione vedono tutti i fatti.
	DeferStart bool
}

// Create crea un elemento pubblicato (con numero) nello stato iniziale del workflow.
func (s *Service) Create(ctx context.Context, tx pgx.Tx, actor Actor, in CreateInput) (*Element, error) {
	var err error
	if in.Title, err = CheckNewTitle(in.Title); err != nil {
		return nil, err
	}
	t, err := LoadType(ctx, tx, in.TypeKey)
	if err != nil {
		return nil, err
	}
	q := elementsql.New(tx)
	archived, err := q.IsElementTypeArchived(ctx, t.ID)
	if err != nil {
		return nil, err
	}
	if archived {
		return nil, Invalid("type", "il tipo %s è archiviato: non si possono creare elementi nuovi", t.Name)
	}
	// Numerazione: lock di riga sullo spazio, il numero non si ripete mai. Prima il lock dell'audit
	// (lo stesso ordine di chi ha già scritto un evento nella transazione): senza, due creazioni
	// concorrenti possono andare in deadlock (una tiene la riga e aspetta l'audit, l'altra il contrario).
	if err := audit.LockChain(ctx, tx); err != nil {
		return nil, err
	}
	// La chiave la assegna il database (elements.ref); un tipo standard riceve qui il suo prefisso
	// se non l'ha ancora (keys.go).
	if err := EnsureTypeRefPrefix(ctx, tx, t); err != nil {
		return nil, err
	}
	spaceID, number, err := NextElementNumber(ctx, q, in.SpaceKey, t)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound("space", "space", "spazio inesistente o tipo non ammesso nello spazio")
	}
	if err != nil {
		return nil, err
	}
	stateID, err := InitialStateID(t)
	if err != nil {
		return nil, err
	}
	defs, err := LoadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return nil, err
	}
	fields, rows, err := Normalize(ctx, tx, defs, nil, in.Fields, false)
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	fieldsJSON, err := JsonObject(fields)
	if err != nil {
		return nil, err
	}
	err = q.InsertElement(ctx, elementsql.InsertElementParams{ID: id, SpaceID: spaceID, TypeID: t.ID, Number: number, Title: in.Title,
		BodyText: in.BodyText, StateID: stateID, AssigneeID: sqlval.OptionalString(in.AssigneeID), MemberID: sqlval.OptionalString(actor.MemberID),
		ParentID: sqlval.OptionalString(in.ParentID), Fields: fieldsJSON})
	if err != nil {
		return nil, err
	}
	if err := SyncValues(ctx, tx, id, defs, rows); err != nil {
		return nil, err
	}
	if err := AddActivity(ctx, tx, id, actor.MemberID, "created", "", map[string]any{"type": t.Key, "state": t.Workflow.Initial}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{
		Action: "element.create", EntityType: t.Key, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: WithRuleAudit(ctx, map[string]any{"space": in.SpaceKey, "number": number}),
	}); err != nil {
		return nil, err
	}
	reader := ReadBack(actor)
	if actor.MemberID == "" {
		reader = SystemReader // creato da un'automazione a tempo: nessun membro
	}
	el, err := s.Get(ctx, tx, reader, id)
	if err != nil || in.DeferStart {
		return el, err
	}
	return s.StartProcess(ctx, tx, actor, el)
}

// CheckNewTitle ripulisce il titolo di un elemento nuovo e ne controlla presenza e lunghezza.
func CheckNewTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" {
		return "", InvalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if len(title) > 500 {
		return "", TooLong("title", 500, "titolo troppo lungo (massimo 500 caratteri)")
	}
	return title, nil
}

// InitialStateID dà lo stato iniziale del workflow del tipo (nessuno se il tipo non ha un workflow).
func InitialStateID(t *TypeInfo) (*string, error) {
	if t.Workflow.Initial == "" {
		return nil, nil
	}
	st, ok := t.State(t.Workflow.Initial)
	if !ok {
		return nil, fmt.Errorf("workflow del tipo %s: stato iniziale %q inesistente", t.Key, t.Workflow.Initial)
	}
	return &st.ID, nil
}

// WithRuleAudit aggiunge all'audit di una modifica la regola che l'ha fatta, se c'è.
func WithRuleAudit(ctx context.Context, p map[string]any) map[string]any {
	if o := OriginOf(ctx); o != "" {
		p["origin"] = o
	}
	if run, ok := RunOf(ctx); ok {
		p["rule"] = run.Rule.Key
		p["rule_version"] = run.Version
		if run.ProcessID != "" {
			p["process_id"] = run.ProcessID
		}
	}
	return p
}

// LockForWrite carica e blocca la riga dell'elemento, verificando lettura e scrittura.
func (s *Service) LockForWrite(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (*Element, error) {
	// Testuale come in Get: selectElement è il frammento condiviso, con il lock di riga.
	el, err := ScanElement(tx.QueryRow(ctx, SelectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if ok, err := s.CanRead(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	} else if !ok {
		return nil, s.readDenied(ctx, tx, actor, el)
	}
	return el, nil
}

// canWrite: con element.write si modifica; il segnalatore può correggere la propria
// richiesta finché è in uno stato iniziale (categoria "todo").
func canWrite(actor Actor, el *Element) bool {
	if WritesOn(actor, el.UnitID, el.SharedWrite) {
		return true
	}
	return el.ReporterID != nil && *el.ReporterID == actor.MemberID && el.StateCategory == "todo"
}

// WritesOn: element.write sull'organizzazione, sull'unità responsabile dell'elemento (o una sopra) o su
// un'unità con cui è condiviso in collaborazione. È il controllo che i moduli usano al posto di
// actor.Has("element.write") quando agiscono su un elemento preciso.
func WritesOn(actor Actor, unitID *string, sharedWrite []string) bool {
	if actor.Has("element.write") || (unitID != nil && actor.HasOn("element.write", *unitID)) {
		return true
	}
	return slices.ContainsFunc(sharedWrite, func(u string) bool { return slices.Contains(actor.Reach["element.write"], u) })
}

// WritesElement: WritesOn per un elemento di cui si conosce solo l'id.
func WritesElement(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (bool, error) {
	if actor.Has("element.write") {
		return true, nil
	}
	if len(actor.Units["element.write"]) == 0 || !IsUUID(elementID) {
		return false, nil
	}
	row, err := elementsql.New(tx).ElementUnitAccess(ctx, elementID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return err == nil && WritesOn(actor, row.UnitID, row.SharedWrite), err
}

func Keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
