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

// elementColumns ed elementFrom compongono selectElement; la ricerca vi aggiunge la
// colonna del valore di ordinamento (query_plan.go).
const elementColumns = `
	e.id, coalesce(e.ref, ''), s.id, s.key, t.id, t.key, t.name, e.number,
	       e.title, e.body_text, e.state_id, coalesce(o.name, ''), coalesce(o.category, ''),
	       e.assignee_id, e.reporter_id, e.parent_id, e.fields, e.version, e.created_at, e.updated_at, e.resolved_at, e.process_version_id, e.start_at, e.due_at,
	       e.confidential_root_id is not null, e.unit_id, e.shared_write::text[]`

const elementFrom = `
	from elements e
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id`

const selectElement = `select` + elementColumns + elementFrom

func scanElement(row pgx.Row) (*Element, error) {
	return scanElementWith(row)
}

// scanElementWith legge le colonne di selectElement seguite da eventuali colonne extra.
func scanElementWith(row pgx.Row, extra ...any) (*Element, error) {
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

var keyRe = regexp.MustCompile(`^([A-Z][A-Z0-9_]{0,19})-([1-9][0-9]{0,17})$`)
var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Get trova un elemento per chiave leggibile (DEM-12) o per id. Le bozze sono
// visibili solo al proprietario; gli elementi cancellati non si vedono.
//
// Le letture dell'elemento restano testuali: selectElement è un frammento condiviso, composto a runtime
// con filtri diversi da più file (ricerca, liste, blocchi per scrittura), e sqlc non lo esprime.
func (s *Service) Get(ctx context.Context, tx pgx.Tx, actor Actor, ref string) (*Element, error) {
	var row pgx.Row
	if keyRe.MatchString(strings.ToUpper(ref)) {
		// Chiave di oggi o alias (una chiave di prima della rinumerazione, keys.go).
		row = tx.QueryRow(ctx, selectElement+` where e.id = element_ref_id($1) and e.deleted_at is null`, ref)
	} else if uuidRe.MatchString(strings.ToLower(ref)) {
		// Senza membro (i job di sistema, es. le scadenze delle deroghe) non si vedono bozze.
		member := actor.MemberID
		if member == "" {
			member = "00000000-0000-0000-0000-000000000000"
		}
		row = tx.QueryRow(ctx, selectElement+` where e.id = $1 and e.deleted_at is null
			and (not e.is_draft or e.draft_owner_id = $2)`, strings.ToLower(ref), member)
	} else if id := s.catalogCodeID(ctx, tx, ref); id != "" {
		// Codice del catalogo di architettura (APP-MOB): vale come chiave dell'elemento.
		row = tx.QueryRow(ctx, selectElement+` where e.id = $1 and e.deleted_at is null and not e.is_draft`, id)
	} else {
		return nil, ErrNotFound
	}
	el, err := scanElement(row)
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

// catalogCodeID trova l'elemento il cui codice di catalogo (applicazione o capability, es.
// APP-MOB) è quello indicato. Vuoto se non esiste. Il codice di catalogo è in evidenza nelle
// viste di architettura e vale in link e ricerca, come la chiave dell'elemento (ARC-8).
func (s *Service) catalogCodeID(ctx context.Context, tx pgx.Tx, code string) string {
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
	if ok, err := s.typeReadOK(ctx, tx, actor, elementID); err != nil || !ok {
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
	if in.Title, err = checkNewTitle(in.Title); err != nil {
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
		return nil, invalid("type", "il tipo %s è archiviato: non si possono creare elementi nuovi", t.Name)
	}
	// Numerazione: lock di riga sullo spazio, il numero non si ripete mai. Prima il lock dell'audit
	// (lo stesso ordine di chi ha già scritto un evento nella transazione): senza, due creazioni
	// concorrenti possono andare in deadlock (una tiene la riga e aspetta l'audit, l'altra il contrario).
	if err := audit.LockChain(ctx, tx); err != nil {
		return nil, err
	}
	// La chiave la assegna il database (elements.ref); un tipo standard riceve qui il suo prefisso
	// se non l'ha ancora (keys.go).
	if err := ensureTypeRefPrefix(ctx, tx, t); err != nil {
		return nil, err
	}
	spaceID, number, err := nextElementNumber(ctx, q, in.SpaceKey, t)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, NotFound("space", "space", "spazio inesistente o tipo non ammesso nello spazio")
	}
	if err != nil {
		return nil, err
	}
	stateID, err := initialStateID(t)
	if err != nil {
		return nil, err
	}
	defs, err := loadTypeFields(ctx, tx, t.ID)
	if err != nil {
		return nil, err
	}
	fields, rows, err := normalize(ctx, tx, defs, nil, in.Fields, false)
	if err != nil {
		return nil, err
	}
	id := db.NewID()
	fieldsJSON, err := jsonObject(fields)
	if err != nil {
		return nil, err
	}
	err = q.InsertElement(ctx, elementsql.InsertElementParams{ID: id, SpaceID: spaceID, TypeID: t.ID, Number: number, Title: in.Title,
		BodyText: in.BodyText, StateID: stateID, AssigneeID: sqlval.OptionalString(in.AssigneeID), MemberID: sqlval.OptionalString(actor.MemberID),
		ParentID: sqlval.OptionalString(in.ParentID), Fields: fieldsJSON})
	if err != nil {
		return nil, err
	}
	if err := syncValues(ctx, tx, id, defs, rows); err != nil {
		return nil, err
	}
	if err := addActivity(ctx, tx, id, actor.MemberID, "created", "", map[string]any{"type": t.Key, "state": t.Workflow.Initial}, nil); err != nil {
		return nil, err
	}
	if err := audit.Append(ctx, tx, audit.Event{
		Action: "element.create", EntityType: t.Key, EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: withRuleAudit(ctx, map[string]any{"space": in.SpaceKey, "number": number}),
	}); err != nil {
		return nil, err
	}
	reader := readBack(actor)
	if actor.MemberID == "" {
		reader = SystemReader // creato da un'automazione a tempo: nessun membro
	}
	el, err := s.Get(ctx, tx, reader, id)
	if err != nil || in.DeferStart {
		return el, err
	}
	return s.StartProcess(ctx, tx, actor, el)
}

// checkNewTitle ripulisce il titolo di un elemento nuovo e ne controlla presenza e lunghezza.
func checkNewTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if title == "" {
		return "", invalidCode("validation.title_required", "title", "il titolo è obbligatorio")
	}
	if len(title) > 500 {
		return "", TooLong("title", 500, "titolo troppo lungo (massimo 500 caratteri)")
	}
	return title, nil
}

// initialStateID dà lo stato iniziale del workflow del tipo (nessuno se il tipo non ha un workflow).
func initialStateID(t *TypeInfo) (*string, error) {
	if t.Workflow.Initial == "" {
		return nil, nil
	}
	st, ok := t.state(t.Workflow.Initial)
	if !ok {
		return nil, fmt.Errorf("workflow del tipo %s: stato iniziale %q inesistente", t.Key, t.Workflow.Initial)
	}
	return &st.ID, nil
}

// UpdateInput: solo i campi valorizzati cambiano. Version è obbligatoria (lock ottimistico).
type UpdateInput struct {
	Version  int
	Title    *string
	BodyText *string
	Fields   map[string]any
	// Manual: la modifica è fatta a mano (scheda, modifica in blocco, board): vale il controllo degli elementi
	// chiusi e delle richieste in approvazione (CheckEditable). Import, regole e moduli non lo impostano.
	Manual bool
}

// CheckEditable dice se un elemento si può modificare a mano: non se è chiuso (fatto o annullato: prima lo si
// riapre), per una richiesta di approvazione non finché c'è un'approvazione in attesa (prima la si ritira), e non
// se il suo modulo ne ha fermato il contenuto (frozen_content.go).
// Commenti, allegati, osservatori e ruoli non passano da qui.
func (s *Service) CheckEditable(ctx context.Context, tx pgx.Tx, el *Element) error {
	if err := s.checkOpen(ctx, tx, el); err != nil {
		return err
	}
	return s.ContentLocked(ctx, tx, el)
}

// ManualEditAccess verifica i vincoli della modifica manuale sul titolo e sul testo di un
// elemento letto con Get. In diagnosi non prende lock e non registra interventi d’ufficio.
// Le regole sui singoli campi rimangono valutate sui valori proposti durante la modifica.
func (s *Service) ManualEditAccess(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) error {
	if ok, err := s.writeBySpace(ctx, tx, actor, el); err != nil {
		return err
	} else if !ok {
		return ErrForbidden
	}
	if err := s.CheckEditable(ctx, tx, el); err != nil {
		var ve *ValidationError
		if !ActsAsAdmin(actor) || !errors.As(err, &ve) {
			return err
		}
	}
	return s.CheckRequesterLock(ctx, tx, actor, el)
}

// checkOpen: l'elemento non è chiuso né in approvazione.
func (s *Service) checkOpen(ctx context.Context, tx pgx.Tx, el *Element) error {
	if el.StateCategory == "done" || el.StateCategory == "cancelled" {
		return InvalidParams("validation.element.closed", "state", map[string]any{"key": el.Key},
			"%s è chiuso: per modificarlo riaprilo", el.Key)
	}
	if el.TypeKey == "business_request" {
		n, err := elementsql.New(tx).CountPendingApprovals(ctx, el.ID)
		if err != nil {
			return err
		}
		if n > 0 {
			return InvalidParams("validation.element.in_approval", "state", map[string]any{"key": el.Key},
				"%s è in approvazione: per modificarla ritira la richiesta di approvazione", el.Key)
		}
	}
	return nil
}

// CheckEditableByID è CheckEditable partendo dall'identificatore o dalla chiave (con il controllo di lettura di Get).
func (s *Service) CheckEditableByID(ctx context.Context, tx pgx.Tx, actor Actor, id string) error {
	el, err := s.Get(ctx, tx, actor, id)
	if err != nil {
		return err
	}
	return s.checkEditableFor(ctx, tx, actor, el)
}

// checkEditableFor è CheckEditable per una persona: chi amministra l'organizzazione modifica d'ufficio anche
// un elemento chiuso o una richiesta in approvazione (ufficio.go); la storia lo segna una volta.
func (s *Service) checkEditableFor(ctx context.Context, tx pgx.Tx, actor Actor, el *Element) error {
	err := s.checkOpen(ctx, tx, el)
	var ve *ValidationError
	if err == nil {
		// Aperto: resta il contenuto fermo dal suo modulo, che chi amministra cambia d'ufficio allo stesso modo.
		return s.CheckContent(ctx, tx, actor, el)
	}
	if !ActsAsAdmin(actor) || !errors.As(err, &ve) {
		return err
	}
	return RecordByAdmin(ctx, tx, actor, ByAdmin{Action: "element.edit_locked", ElementID: el.ID, Once: true,
		Extra: map[string]any{"why": ve.Code}})
}

func (s *Service) Update(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, in UpdateInput) (*Element, error) {
	return s.update(ctx, tx, actor, elementID, in, false)
}

// update è Update; byRule = la modifica la fa un'azione di regola (set_field), con l'autorità
// del processo pubblicato: senza i controlli di lettura e scrittura di chi ha causato l'evento
// e senza il controllo della versione (la riga è bloccata qui).
func (s *Service) update(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, in UpdateInput, byRule bool) (*Element, error) {
	el, err := s.lockForUpdate(ctx, tx, actor, elementID, in, byRule)
	if err != nil {
		return nil, err
	}
	changes := map[string]any{}
	title, body, err := contentChanges(el, in, changes)
	if err != nil {
		return nil, err
	}
	fields := el.Fields
	var derived []string
	var overrides []overrideChange
	if len(in.Fields) > 0 {
		if fields, derived, overrides, err = s.updateFields(ctx, tx, actor, el, in, byRule, changes); err != nil {
			return nil, err
		}
	}
	if len(changes) == 0 {
		return el, nil
	}
	if err := writeElementContent(ctx, tx, el.ID, actor.MemberID, title, body, fields); err != nil {
		return nil, err
	}
	if err := recordUpdate(ctx, tx, actor, el, title, fields, changes, overrides); err != nil {
		return nil, err
	}
	reader := actor
	if byRule {
		reader = SystemReader
	}
	after, err := s.Get(ctx, tx, reader, el.ID)
	if err != nil {
		return nil, err
	}
	// Regole «change:<campo>» dei campi che hanno davvero cambiato valore.
	changed := append(changedFields(el.Fields, fields, keys(in.Fields)), derived...)
	if title != el.Title {
		changed = append(changed, "titolo")
	}
	if err := s.runChangeRules(ctx, tx, actor, el, after, changed); err != nil {
		return nil, err
	}
	if err := s.fieldsChanged(ctx, tx, FieldsChangedEvent{Element: after, Before: el.Fields, Changed: changed, Actor: actor, ByRule: byRule}); err != nil {
		return nil, err
	}
	if len(changed) == 0 {
		return after, nil
	}
	return s.Get(ctx, tx, reader, el.ID)
}

// lockForUpdate legge e blocca l'elemento da modificare: una regola lo legge senza controlli, una persona
// con permesso di scrittura, versione, modificabilità e blocco per fase di chi ha aperto l'elemento.
func (s *Service) lockForUpdate(ctx context.Context, tx pgx.Tx, actor Actor, elementID string, in UpdateInput, byRule bool) (*Element, error) {
	if byRule {
		// Testuale come in Get: selectElement è il frammento condiviso, con il lock di riga.
		el, err := scanElement(tx.QueryRow(ctx, selectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return el, err
	}
	el, err := s.lockForWrite(ctx, tx, actor, elementID)
	if err != nil {
		return nil, err
	}
	if ok, err := s.writeBySpace(ctx, tx, actor, el); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrForbidden
	}
	if el.Version != in.Version {
		return nil, ErrConflict
	}
	if in.Manual {
		if err := s.checkEditableFor(ctx, tx, actor, el); err != nil {
			return nil, err
		}
	}
	// Blocco per fase di chi ha aperto l'elemento (fields_blocks.go): dopo l'invio lo modifica solo
	// quando gli torna indietro.
	if err := s.CheckRequesterLock(ctx, tx, actor, el); err != nil {
		return nil, err
	}
	return el, nil
}

// contentChanges calcola titolo e corpo dopo la modifica e segna in changes ciò che è cambiato.
func contentChanges(el *Element, in UpdateInput, changes map[string]any) (title, body string, err error) {
	title, body = el.Title, el.BodyText
	if in.Title != nil && strings.TrimSpace(*in.Title) != el.Title {
		title = strings.TrimSpace(*in.Title)
		if title == "" || len(title) > 500 {
			return "", "", TooLong("title", 500, "titolo obbligatorio, massimo 500 caratteri")
		}
		changes["title"] = [2]string{el.Title, title}
	}
	if in.BodyText != nil && *in.BodyText != el.BodyText {
		body = *in.BodyText
		changes["body"] = true
	}
	return title, body, nil
}

// updateFields normalizza e salva i campi personalizzati della modifica, segna in changes quelli toccati
// e quelli calcolati che cambiano di conseguenza, e restituisce i valori nuovi con le deroghe cambiate.
func (s *Service) updateFields(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, in UpdateInput, byRule bool, changes map[string]any) (fields map[string]any, derived []string, overrides []overrideChange, err error) {
	defs, err := loadTypeFields(ctx, tx, el.TypeID)
	if err != nil {
		return nil, nil, nil, err
	}
	var rows []valueRow
	fields, rows, err = normalize(ctx, tx, defs, el.Fields, in.Fields, true)
	if err != nil {
		return nil, nil, nil, err
	}
	if err := s.checkRequiredKept(ctx, tx, el, defs, in.Fields, fields); err != nil {
		return nil, nil, nil, err
	}
	// Campi bloccati dopo la fase (fields_blocks.go): per tutti tranne chi amministra, che li modifica
	// d'ufficio (LockedByAdmin); le regole del processo invece scrivono.
	if !byRule {
		err := s.checkFieldLocks(ctx, tx, el, defs, changedFields(el.Fields, fields, keys(in.Fields)))
		if err := LockedByAdmin(ctx, tx, actor, el, err, false); err != nil {
			return nil, nil, nil, err
		}
	}
	if err := syncValues(ctx, tx, el.ID, defs, rows); err != nil {
		return nil, nil, nil, err
	}
	for k := range in.Fields {
		changes["fields."+k] = true
	}
	// I campi calcolati che cambiano da soli per il nuovo valore di un campo da cui dipendono.
	for _, k := range derivedChanges(defs, el.Fields, fields, in.Fields) {
		changes["fields."+k] = true
		derived = append(derived, k)
	}
	return fields, derived, overrideChanges(el.Fields, fields), nil
}

// recordUpdate scrive nella storia una voce per ogni modifica, poi la voce di registro della modifica.
func recordUpdate(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, title string, fields map[string]any, changes map[string]any, overrides []overrideChange) error {
	for k := range changes {
		var added, removed any
		if k == "title" {
			removed, added = el.Title, title
		} else if strings.HasPrefix(k, "fields.") {
			f := strings.TrimPrefix(k, "fields.")
			removed, added = el.Fields[f], fields[f]
		}
		if err := addActivity(ctx, tx, el.ID, actor.MemberID, "field", k, added, removed); err != nil {
			return err
		}
	}
	payload := map[string]any{"changed": keys(changes)}
	for _, o := range overrides {
		if err := addOverrideActivity(ctx, tx, el.ID, actor.MemberID, o); err != nil {
			return err
		}
		if o.After != nil {
			payload["override_"+o.Key] = o.After["reason"]
		} else {
			payload["override_removed_"+o.Key] = true
		}
	}
	return audit.Append(ctx, tx, audit.Event{Action: "element.update", EntityType: el.TypeKey, EntityID: el.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP,
		Payload: withRuleAudit(ctx, payload)})
}

// withRuleAudit aggiunge all'audit di una modifica la regola che l'ha fatta, se c'è.
func withRuleAudit(ctx context.Context, p map[string]any) map[string]any {
	if o := originOf(ctx); o != "" {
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

// CheckUpdate controlla una modifica come Update, senza scriverla: permesso di scrittura,
// campi del tipo e valori, obbligatori della fase. Fa solo letture (va bene in una transazione
// di sola lettura): la usa chi prepara una proposta da confermare dopo, come l'assistente.
func (s *Service) CheckUpdate(ctx context.Context, tx pgx.Tx, actor Actor, el *Element, in UpdateInput) error {
	if ok, err := s.writeBySpace(ctx, tx, actor, el); err != nil {
		return err
	} else if !ok {
		return ErrForbidden
	}
	if err := s.CheckRequesterLock(ctx, tx, actor, el); err != nil {
		return err
	}
	if len(in.Fields) == 0 {
		return nil
	}
	defs, err := loadTypeFields(ctx, tx, el.TypeID)
	if err != nil {
		return err
	}
	fields, _, err := normalize(ctx, tx, defs, el.Fields, in.Fields, true)
	if err != nil {
		return err
	}
	err = s.checkFieldLocks(ctx, tx, el, defs, changedFields(el.Fields, fields, keys(in.Fields)))
	if err := LockedByAdmin(ctx, tx, actor, el, err, true); err != nil {
		return err
	}
	return s.checkRequiredKept(ctx, tx, el, defs, in.Fields, fields)
}

// checkRequiredKept rifiuta di svuotare un campo obbligatorio nella fase attuale
// (sempre obbligatorio, oppure obbligatorio da una fase già raggiunta, e visibile).
func (s *Service) checkRequiredKept(ctx context.Context, tx pgx.Tx, el *Element, defs []FieldDef, in, after map[string]any) error {
	var states []State
	var facts Facts
	for _, d := range defs {
		if _, touched := in[d.Key]; !touched || !isEmptyValue(after[d.Key]) || isEmptyValue(el.Fields[d.Key]) {
			continue
		}
		if !d.Required && d.RequiredFrom == "" {
			continue
		}
		if states == nil {
			fl, err := s.flowOf(ctx, tx, el)
			if err != nil {
				return err
			}
			states = fl.states
			if states == nil {
				states = []State{}
			}
		}
		if !d.requiredIn(states, el.State) {
			continue
		}
		if d.VisibleWhen != "" {
			if facts == nil {
				f, err := s.ElementFacts(ctx, tx, el)
				if err != nil {
					return err
				}
				facts = f
			}
			if !d.visibleWith(facts) {
				continue
			}
		}
		if el.State != "" {
			return Required(d.Key, "«%s» è obbligatorio nella fase «%s»: non si può svuotare", d.Name, el.State)
		}
		return Required(d.Key, "«%s» è obbligatorio: non si può svuotare", d.Name)
	}
	return nil
}

// lockForWrite carica e blocca la riga dell'elemento, verificando lettura e scrittura.
func (s *Service) lockForWrite(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (*Element, error) {
	// Testuale come in Get: selectElement è il frammento condiviso, con il lock di riga.
	el, err := scanElement(tx.QueryRow(ctx, selectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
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

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
