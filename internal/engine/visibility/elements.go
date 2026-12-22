package visibility

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/config"
	"regia/internal/engine/core"
	"regia/internal/engine/internal/elementsql"
)

// ElementColumns ed elementFrom compongono selectElement; la ricerca vi aggiunge la
// colonna del valore di ordinamento (query_plan.go).
const ElementColumns = `
	e.id, coalesce(e.ref, ''), s.id, s.key, t.id, t.key, t.name, e.number,
	       e.title, e.body_text, e.state_id, coalesce(o.name, ''), coalesce(o.category, ''),
	       e.assignee_id, e.reporter_id, e.parent_id, e.fields, e.version, e.created_at, e.updated_at, e.resolved_at, e.process_version_id, e.start_at, e.due_at,
	       e.confidential_root_id is not null, e.unit_id, e.shared_write::text[]`

// ElementFrom è la parte «from» delle query che leggono un elemento con spazio, tipo e stato.
const ElementFrom = `
	from elements e
	join spaces s on s.tenant_id = e.tenant_id and s.id = e.space_id
	join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id
	left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id`

// SelectElement è la query di lettura di un elemento, da completare con le condizioni.
const SelectElement = `select` + ElementColumns + ElementFrom

// ScanElement legge le colonne di ElementColumns da una riga.
func ScanElement(row pgx.Row) (*core.Element, error) {
	return ScanElementWith(row)
}

// ScanElementWith legge le colonne di selectElement seguite da eventuali colonne extra.
func ScanElementWith(row pgx.Row, extra ...any) (*core.Element, error) {
	el := &core.Element{}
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

// KeyRe riconosce il riferimento leggibile di un elemento (PREFISSO-numero).
var KeyRe = regexp.MustCompile(`^([A-Z][A-Z0-9_]{0,19})-([1-9][0-9]{0,17})$`)

// Get trova un elemento per chiave leggibile (DEM-12) o per id. Le bozze sono
// visibili solo al proprietario; gli elementi cancellati non si vedono.
//
// Le letture dell'elemento restano testuali: selectElement è un frammento condiviso, composto a runtime
// con filtri diversi da più file (ricerca, liste, blocchi per scrittura), e sqlc non lo esprime.
func (s *Service) Get(ctx context.Context, tx pgx.Tx, actor core.Actor, ref string) (*core.Element, error) {
	var row pgx.Row
	if KeyRe.MatchString(strings.ToUpper(ref)) {
		// Chiave di oggi o alias (una chiave di prima della rinumerazione, keys.go).
		row = tx.QueryRow(ctx, SelectElement+` where e.id = element_ref_id($1) and e.deleted_at is null`, ref)
	} else if config.UuidRe.MatchString(strings.ToLower(ref)) {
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
		return nil, core.ErrNotFound
	}
	el, err := ScanElement(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.ErrNotFound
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
func (s *Service) CanRead(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (bool, error) {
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

// LockForWrite carica e blocca la riga dell'elemento, verificando lettura e scrittura.
func (s *Service) LockForWrite(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (*core.Element, error) {
	// Testuale come in Get: selectElement è il frammento condiviso, con il lock di riga.
	el, err := ScanElement(tx.QueryRow(ctx, SelectElement+` where e.id = $1 and e.deleted_at is null for update of e`, elementID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, core.ErrNotFound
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
func canWrite(actor core.Actor, el *core.Element) bool {
	if WritesOn(actor, el.UnitID, el.SharedWrite) {
		return true
	}
	return el.ReporterID != nil && *el.ReporterID == actor.MemberID && el.StateCategory == "todo"
}

// WritesOn: element.write sull'organizzazione, sull'unità responsabile dell'elemento (o una sopra) o su
// un'unità con cui è condiviso in collaborazione. È il controllo che i moduli usano al posto di
// actor.Has("element.write") quando agiscono su un elemento preciso.
func WritesOn(actor core.Actor, unitID *string, sharedWrite []string) bool {
	if actor.Has("element.write") || (unitID != nil && actor.HasOn("element.write", *unitID)) {
		return true
	}
	return slices.ContainsFunc(sharedWrite, func(u string) bool { return slices.Contains(actor.Reach["element.write"], u) })
}
