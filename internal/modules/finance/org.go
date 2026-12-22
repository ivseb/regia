package finance

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// Organizzazione: albero delle unità, persone con un ruolo
// nell'unità (responsabile, referente finanziario, membro), ricerca e import CSV con
// anteprima. La struttura la legge ogni membro (serve a indicare l'unità richiedente);
// la modificano gli amministratori del tenant e chi ha finance.write.

// Ruoli di una persona in un'unità.
const (
	RoleManager    = "manager"
	RoleFinanceRef = "finance_ref"
	RoleMember     = "member"
)

// Tipi che si scelgono dall'organigramma. I team si creano dalle API dei team, ma compaiono
// nell'albero come unità di tipo «team» e di quel tipo non si cambia.
var orgKinds = map[string]bool{"company": true, "division": true, "department": true, "program": true}

const (
	kindTeam     = "team"
	kindSupplier = "supplier"
)

func requireOrgAdmin(a engine.Actor) error {
	if a.Has(rbac.TenantAdmin) || a.Has(rbac.FinanceWrite) {
		return nil
	}
	return engine.ErrForbidden
}

func (s *Service) aud(ctx context.Context, tx pgx.Tx, a engine.Actor, action, entity, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: entity, EntityID: id, ActorAccountID: a.AccountID,
		ActorMemberID: a.MemberID, IP: a.IP, Payload: payload})
}

// OrgUnit è una riga dell'albero, in ordine di visita (padre prima dei figli).
type OrgUnit struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	ParentID    *string `json:"parent_id"`
	Kind        string  `json:"kind"`
	Code        *string `json:"code"`
	ManagerID   *string `json:"manager_id"`
	ManagerName *string `json:"manager_name"`
	Archived    bool    `json:"archived"`
	Depth       int     `json:"depth"`
	Path        string  `json:"path"` // «Società › Area › Reparto»
	Members     int     `json:"members"`
	Children    int     `json:"children"`
	ExpiresOn   *string `json:"expires_on"` // solo per i programmi
	// Visibility: chi non ha incarichi sull'unità ne vede nulla (restricted), la sintesi pubblicata
	// (summary) o tutto in lettura (open).
	Visibility string `json:"visibility"`
	// MemberRole: il ruolo che ha chi fa parte dell'unità, anche sulle sotto-unità; nessuno = nil.
	MemberRoleID   *string `json:"member_role_id"`
	MemberRoleName *string `json:"member_role_name"`
}

// OrgUnits elenca le unità ad albero. q cerca nel nome e nel codice (elenco piatto con il
// percorso), limit limita le righe (predefinito 500, massimo 2000).
func (s *Service) OrgUnits(ctx context.Context, tx pgx.Tx, q string, limit int, includeArchived bool) ([]OrgUnit, error) {
	if limit <= 0 || limit > 2000 {
		limit = 500
	}
	q = strings.ToLower(strings.TrimSpace(q))
	rows, err := structuresql.New(tx).OrgUnits(ctx, structuresql.OrgUnitsParams{IncludeArchived: includeArchived, Q: q, MaxRows: int32(limit)})
	if err != nil {
		return []OrgUnit{}, err
	}
	out := make([]OrgUnit, 0, len(rows))
	for _, r := range rows {
		u := OrgUnit{ID: r.ID, Name: r.Name, ParentID: r.ParentID, Kind: r.Kind, Code: r.Code, ManagerID: r.ManagerID, ManagerName: r.ManagerName,
			Archived: r.Archived, Depth: int(r.Depth), Path: r.Path, Members: int(r.Members), Children: int(r.Children), Visibility: r.Visibility,
			MemberRoleID: r.MemberRoleID, MemberRoleName: r.MemberRoleName}
		if r.ExpiresOn != nil {
			v := r.ExpiresOn.Format(time.DateOnly)
			u.ExpiresOn = &v
		}
		out = append(out, u)
	}
	return out, nil
}

func (s *Service) orgUnit(ctx context.Context, tx pgx.Tx, id string) (*OrgUnit, error) {
	all, err := s.OrgUnits(ctx, tx, "", 2000, true)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			return &all[i], nil
		}
	}
	return nil, engine.ErrNotFound
}

// OrgUnitInput: i campi assenti restano come sono (nome e tipo si impostano alla creazione).
type OrgUnitInput struct {
	Name         *string `json:"name"`
	ParentID     *string `json:"parent_id"` // alla creazione; per spostare si usa MoveOrgUnit
	Kind         *string `json:"kind"`
	Code         *string `json:"code"`       // "" toglie il codice
	ManagerID    *string `json:"manager_id"` // "" toglie il responsabile
	Archived     *bool   `json:"archived"`
	ExpiresOn    *string `json:"expires_on"`     // data (AAAA-MM-GG) di fine di un programma; "" la toglie
	Visibility   *string `json:"visibility"`     // restricted, summary, open
	MemberRoleID *string `json:"member_role_id"` // "" = nessun ruolo d'appartenenza
}

func (in *OrgUnitInput) clean() error {
	if in.Name != nil {
		v := strings.TrimSpace(*in.Name)
		if v == "" || len([]rune(v)) > 120 {
			return engine.TooLong("name", 120, "il nome è obbligatorio (massimo 120 caratteri)")
		}
		in.Name = &v
	}
	if in.Kind != nil && !orgKinds[*in.Kind] {
		return engine.InvalidValue("kind", "tipo non ammesso (company, division, department, program)")
	}
	if in.ExpiresOn != nil {
		v := strings.TrimSpace(*in.ExpiresOn)
		if v != "" {
			if _, err := time.Parse("2006-01-02", v); err != nil {
				return engine.InvalidValue("expires_on", "la scadenza è una data (AAAA-MM-GG)")
			}
		}
		in.ExpiresOn = &v
	}
	if in.Visibility != nil && !slices.Contains([]string{"restricted", "summary", "open"}, *in.Visibility) {
		return engine.InvalidValue("visibility", "visibilità non ammessa (restricted, summary, open)")
	}
	if in.Code != nil {
		v := strings.TrimSpace(*in.Code)
		if len([]rune(v)) > 40 {
			return engine.TooLong("code", 40, "il codice è lungo al massimo 40 caratteri")
		}
		in.Code = &v
	}
	return nil
}

func (s *Service) checkMember(ctx context.Context, tx pgx.Tx, id, field string) error {
	ok, err := structuresql.New(tx).ActiveMemberExists(ctx, id)
	if err != nil {
		return err
	}
	if !ok {
		return engine.NotFound(field, "member", "persona inesistente o non attiva")
	}
	return nil
}

// checkUnit verifica che l'unità esista e non sia un fornitore: un fornitore sta nell'albero ma si gestisce
// nella sua scheda (persone esterne, affidamenti), quindi qui non si sposta, non si modifica e non fa da padre.
func (s *Service) checkUnit(ctx context.Context, tx pgx.Tx, id, field string) error {
	kind, err := structuresql.New(tx).UnitKind(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return engine.NotFound(field, "unit", "unità inesistente")
		}
		return err
	}
	if kind == kindSupplier {
		return engine.InvalidCode("validation.finance.unit_is_supplier", field, "un fornitore si gestisce nella sua scheda")
	}
	return nil
}

// CreateOrgUnit aggiunge un'unità sotto un padre (o in cima).
func (s *Service) CreateOrgUnit(ctx context.Context, tx pgx.Tx, a engine.Actor, in OrgUnitInput) (*OrgUnit, error) {
	if err := requireOrgAdmin(a); err != nil {
		return nil, err
	}
	if in.Name == nil {
		return nil, engine.Required("name", "il nome è obbligatorio")
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	kind := "department"
	if in.Kind != nil {
		kind = *in.Kind
	}
	var parent, manager *string
	if in.ParentID != nil && *in.ParentID != "" {
		if err := s.checkUnit(ctx, tx, *in.ParentID, "parent_id"); err != nil {
			return nil, err
		}
		parent = in.ParentID
	}
	if in.ManagerID != nil && *in.ManagerID != "" {
		if err := s.checkMember(ctx, tx, *in.ManagerID, "manager_id"); err != nil {
			return nil, err
		}
		manager = in.ManagerID
	}
	if in.ExpiresOn != nil && *in.ExpiresOn != "" && kind != "program" {
		return nil, engine.InvalidValue("expires_on", "la scadenza vale solo per i programmi")
	}
	id := db.NewID()
	if err := structuresql.New(tx).InsertOrgUnit(ctx, structuresql.InsertOrgUnitParams{ID: id, Name: *in.Name, ParentID: parent, Kind: kind,
		Code: emptyToNil(in.Code), ManagerID: manager, ExpiresOn: sqlval.Deref(in.ExpiresOn)}); err != nil {
		if isUnique(err) {
			return nil, engine.Duplicate("code", "il codice è già usato da un'altra unità")
		}
		return nil, err
	}
	if err := s.audTyped(ctx, tx, a, "org.unit.create", "org_unit", id, orgUnitCreateAudit{ParentID: parent, Kind: kind}); err != nil {
		return nil, err
	}
	return s.orgUnit(ctx, tx, id)
}

// UpdateOrgUnit modifica nome, tipo, codice, responsabile e archiviazione. Un'unità con
// stanziamenti non si cancella: si archivia.
func (s *Service) UpdateOrgUnit(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in OrgUnitInput) (*OrgUnit, error) {
	if err := requireOrgAdmin(a); err != nil {
		return nil, err
	}
	if err := in.clean(); err != nil {
		return nil, err
	}
	q := structuresql.New(tx)
	curKind, err := q.LockUnitKind(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.ErrNotFound
		}
		return nil, err
	}
	if err := s.checkOrgUnitChange(ctx, tx, q, id, curKind, in); err != nil {
		return nil, err
	}
	patch := orgUnitPatch(id, in)
	if err := unitAccessFields(ctx, tx, in, &patch); err != nil {
		return nil, err
	}
	if n := patchedFields(patch); n > 0 {
		if err := q.PatchOrgUnit(ctx, patch); err != nil {
			if isUnique(err) {
				return nil, engine.Duplicate("code", "il codice è già usato da un'altra unità")
			}
			return nil, err
		}
		if err := s.audTyped(ctx, tx, a, "org.unit.update", "org_unit", id, orgUnitUpdateAudit{Fields: n}); err != nil {
			return nil, err
		}
	}
	return s.orgUnit(ctx, tx, id)
}

// checkOrgUnitChange controlla che la modifica sia ammessa per il tipo attuale dell'unità: non un fornitore, non il tipo
// di un team, scadenza solo per i programmi, responsabile valido, nessuna archiviazione con unità attive sotto.
func (s *Service) checkOrgUnitChange(ctx context.Context, tx pgx.Tx, q *structuresql.Queries, id, curKind string, in OrgUnitInput) error {
	if curKind == kindSupplier {
		return engine.InvalidCode("validation.finance.unit_is_supplier", "id", "un fornitore si gestisce nella sua scheda")
	}
	if in.Kind != nil && curKind == kindTeam {
		return engine.InvalidValue("kind", "il tipo di un team non si cambia")
	}
	finalKind := curKind
	if in.Kind != nil {
		finalKind = *in.Kind
	}
	if in.ExpiresOn != nil && *in.ExpiresOn != "" && finalKind != "program" {
		return engine.InvalidValue("expires_on", "la scadenza vale solo per i programmi")
	}
	if in.ManagerID != nil && *in.ManagerID != "" {
		if err := s.checkMember(ctx, tx, *in.ManagerID, "manager_id"); err != nil {
			return err
		}
	}
	if in.Archived != nil && *in.Archived {
		kids, err := q.CountActiveChildren(ctx, &id)
		if err != nil {
			return err
		}
		if kids > 0 {
			return engine.InvalidParams("validation.finance.unit_has_children", "archived", map[string]any{"n": int(kids)}, "archivia prima le unità che stanno sotto (%d)", kids)
		}
	}
	return nil
}

// orgUnitPatch traduce i campi presenti nella richiesta nei parametri di modifica dell'unità.
func orgUnitPatch(id string, in OrgUnitInput) structuresql.PatchOrgUnitParams {
	patch := structuresql.PatchOrgUnitParams{ID: id}
	if in.Name != nil {
		patch.SetName, patch.NewName = true, *in.Name
	}
	if in.Kind != nil {
		patch.SetKind, patch.NewKind = true, *in.Kind
	}
	if in.Code != nil {
		patch.SetCode, patch.NewCode = true, emptyToNil(in.Code)
	}
	if in.ManagerID != nil {
		patch.SetManager, patch.NewManagerID = true, emptyToNil(in.ManagerID)
	}
	if in.Archived != nil {
		patch.SetArchived, patch.NewArchived = true, *in.Archived
	}
	if in.ExpiresOn != nil {
		patch.SetExpires, patch.NewExpiresOn = true, *in.ExpiresOn
	}
	return patch
}

// unitAccessFields aggiunge all'aggiornamento visibilità e ruolo d'appartenenza. Il ruolo
// d'appartenenza è un ruolo che vale su un'unità, mai d'amministrazione o di gestione degli accessi.
func unitAccessFields(ctx context.Context, tx pgx.Tx, in OrgUnitInput, patch *structuresql.PatchOrgUnitParams) error {
	if in.Visibility != nil {
		patch.SetVisibility, patch.NewVisibility = true, *in.Visibility
	}
	if in.MemberRoleID == nil {
		return nil
	}
	patch.SetMemberRole = true
	if *in.MemberRoleID == "" {
		patch.NewMemberRoleID = nil
		return nil
	}
	ok, err := structuresql.New(tx).UnitRoleAllowed(ctx, *in.MemberRoleID)
	if err != nil {
		return err
	}
	if !ok {
		return engine.InvalidValue("member_role_id", "questo ruolo non vale su un'unità")
	}
	patch.NewMemberRoleID = in.MemberRoleID
	return nil
}

// MoveOrgUnit sposta un'unità sotto un altro padre (vuoto = in cima). Lo spostamento sotto
// sé stessa o un suo discendente è rifiutato.
func (s *Service) MoveOrgUnit(ctx context.Context, tx pgx.Tx, a engine.Actor, id, parentID string) (*OrgUnit, error) {
	if err := requireOrgAdmin(a); err != nil {
		return nil, err
	}
	if err := s.checkUnit(ctx, tx, id, "id"); err != nil {
		return nil, err
	}
	q := structuresql.New(tx)
	var parent *string
	if parentID != "" {
		if err := s.checkUnit(ctx, tx, parentID, "parent_id"); err != nil {
			return nil, err
		}
		cycle, err := q.UnitInSubtree(ctx, structuresql.UnitInSubtreeParams{Candidate: parentID, Root: id})
		if err != nil {
			return nil, err
		}
		if cycle != nil && *cycle {
			return nil, engine.InvalidCode("validation.finance.unit_move_into_self", "parent_id", "non si può spostare un'unità sotto sé stessa o sotto una delle sue unità")
		}
		parent = &parentID
	}
	if err := q.MoveOrgUnit(ctx, structuresql.MoveOrgUnitParams{ID: id, ParentID: parent}); err != nil {
		return nil, err
	}
	if err := s.audTyped(ctx, tx, a, "org.unit.move", "org_unit", id, orgUnitMoveAudit{ParentID: parent}); err != nil {
		return nil, err
	}
	return s.orgUnit(ctx, tx, id)
}

// ---------------------------------------------------------------------
// Persone nelle unità
// ---------------------------------------------------------------------

type OrgMember struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}

func (s *Service) OrgUnitMembers(ctx context.Context, tx pgx.Tx, unitID string) ([]OrgMember, error) {
	rows, err := structuresql.New(tx).OrgUnitMembers(ctx, unitID)
	if err != nil {
		return []OrgMember{}, err
	}
	out := make([]OrgMember, 0, len(rows))
	for _, r := range rows {
		out = append(out, OrgMember{MemberID: r.ID, Name: r.DisplayName, Email: r.Email, Role: r.Role})
	}
	return out, nil
}

// SetOrgMember aggiunge una persona a un'unità o ne cambia il ruolo.
func (s *Service) SetOrgMember(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID, memberID, role string) error {
	if err := requireOrgAdmin(a); err != nil {
		return err
	}
	if role == "" {
		role = RoleMember
	}
	if role != RoleManager && role != RoleFinanceRef && role != RoleMember {
		return engine.InvalidValue("role", "ruolo non ammesso (manager, finance_ref, member)")
	}
	if err := s.checkUnit(ctx, tx, unitID, "unit"); err != nil {
		return err
	}
	if err := s.checkMember(ctx, tx, memberID, "member_id"); err != nil {
		return err
	}
	if err := s.applyOrgRole(ctx, tx, unitID, memberID, role); err != nil {
		return err
	}
	return s.audTyped(ctx, tx, a, "org.member.set", "org_unit", unitID, orgMemberSetAudit{MemberID: memberID, Role: role})
}

// applyOrgRole traduce il ruolo nello schema: il responsabile è uno solo e sta sull'unità
// (assegnarlo a un'altra persona sostituisce il precedente); il referente finanziario è un
// segno sulla riga della persona. Cambiare ruolo a chi era responsabile lo toglie dal ruolo.
func (s *Service) applyOrgRole(ctx context.Context, tx pgx.Tx, unitID, memberID, role string) error {
	q := structuresql.New(tx)
	if role == RoleManager {
		return q.SetUnitManager(ctx, structuresql.SetUnitManagerParams{ID: unitID, ManagerID: &memberID})
	}
	if _, err := q.ClearUnitManager(ctx, structuresql.ClearUnitManagerParams{ID: unitID, ManagerID: &memberID}); err != nil {
		return err
	}
	return q.SetFinanceRef(ctx, structuresql.SetFinanceRefParams{UnitID: unitID, MemberID: memberID, FinanceRef: role == RoleFinanceRef})
}

func (s *Service) RemoveOrgMember(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID, memberID string) error {
	if err := requireOrgAdmin(a); err != nil {
		return err
	}
	q := structuresql.New(tx)
	removed, err := q.RemoveUnitMember(ctx, structuresql.RemoveUnitMemberParams{UnitID: unitID, MemberID: memberID})
	if err != nil {
		return err
	}
	cleared, err := q.ClearUnitManager(ctx, structuresql.ClearUnitManagerParams{ID: unitID, ManagerID: &memberID})
	if err != nil {
		return err
	}
	if removed == 0 && cleared == 0 {
		return engine.ErrNotFound
	}
	return s.audTyped(ctx, tx, a, "org.member.remove", "org_unit", unitID, orgMemberRemoveAudit{MemberID: memberID})
}

// PersonUnits: le unità di una persona, con il ruolo.
type PersonUnit struct {
	UnitID string `json:"unit_id"`
	Name   string `json:"name"`
	Path   string `json:"path"`
	Role   string `json:"role"`
}

type Person struct {
	MemberID string       `json:"member_id"`
	Name     string       `json:"name"`
	Email    string       `json:"email"`
	Units    []PersonUnit `json:"units"`
}

// People cerca una persona per nome o email e mostra le sue unità. Senza q,
// le persone con almeno un'unità. Il responsabile indicato sull'unità (manager_id) conta
// come ruolo «manager».
func (s *Service) People(ctx context.Context, tx pgx.Tx, q string, limit int) ([]Person, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	q = strings.ToLower(strings.TrimSpace(q))
	rows, err := structuresql.New(tx).People(ctx, q)
	if err != nil {
		return []Person{}, err
	}
	out := []Person{}
	idx := map[string]int{}
	for _, r := range rows {
		i, ok := idx[r.MemberID]
		if !ok {
			if len(out) >= limit {
				continue
			}
			out = append(out, Person{MemberID: r.MemberID, Name: r.DisplayName, Email: r.Email, Units: []PersonUnit{}})
			i = len(out) - 1
			idx[r.MemberID] = i
		}
		out[i].Units = append(out[i].Units, PersonUnit{UnitID: r.UnitID, Name: r.UnitName, Path: r.Path, Role: r.Role})
	}
	return out, nil
}

// ---------------------------------------------------------------------
// Import CSV
// ---------------------------------------------------------------------

// Colonne riconosciute (intestazione italiana o inglese): codice, nome, padre (codice
// dell'unità padre), tipo, responsabile (email), referente (email del referente finanziario).
var orgColumns = map[string]string{
	"codice": "code", "code": "code", "nome": "name", "name": "name", "padre": "parent", "parent": "parent",
	"tipo": "kind", "kind": "kind", "responsabile": "manager", "manager": "manager",
	"referente": "finance_ref", "referente finanziario": "finance_ref", "finance_ref": "finance_ref",
}

// OrgImportRow è l'esito di una riga nell'anteprima.
type OrgImportRow struct {
	Line    int    `json:"line"`
	Action  string `json:"action"` // create | update | unchanged | error
	Code    string `json:"code"`
	Name    string `json:"name"`
	Parent  string `json:"parent"`
	Message string `json:"message,omitempty"`
}

type OrgImportReport struct {
	SHA256    string         `json:"sha256"`
	Rows      []OrgImportRow `json:"rows"`
	Create    int            `json:"create"`
	Update    int            `json:"update"`
	Unchanged int            `json:"unchanged"`
	Errors    int            `json:"errors"`
	Applied   bool           `json:"applied"`
}

type orgRow struct {
	line                                          int
	code, name, parent, kind, manager, financeRef string
	hasKind, hasParent, hasManager, hasFinanceRef bool
}

// newOrgCSVReader apre il CSV con il separatore indicato o, se manca, quello più frequente nella prima riga (virgola, punto e virgola, tabulazione).
func newOrgCSVReader(data, delim string) *csv.Reader {
	r := csv.NewReader(strings.NewReader(data))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	switch {
	case delim != "":
		r.Comma = []rune(delim)[0]
	default:
		first, _, _ := strings.Cut(data, "\n")
		switch {
		case strings.Count(first, ";") > strings.Count(first, ","):
			r.Comma = ';'
		case strings.Count(first, "\t") > strings.Count(first, ","):
			r.Comma = '\t'
		}
	}
	return r
}

// orgRowOf legge una riga del CSV nei campi delle colonne riconosciute; empty è vero se tutte le celle sono vuote.
func orgRowOf(rec []string, cols map[int]string, has map[string]bool, line int) (o orgRow, empty bool) {
	o = orgRow{line: line, hasKind: has["kind"], hasParent: has["parent"], hasManager: has["manager"], hasFinanceRef: has["finance_ref"]}
	empty = true
	for i, v := range rec {
		v = strings.TrimSpace(v)
		if v != "" {
			empty = false
		}
		switch cols[i] {
		case "code":
			o.code = v
		case "name":
			o.name = v
		case "parent":
			o.parent = v
		case "kind":
			o.kind = strings.ToLower(v)
		case "manager":
			o.manager = strings.ToLower(v)
		case "finance_ref":
			o.financeRef = strings.ToLower(v)
		}
	}
	return o, empty
}

func parseOrgCSV(data string, delim string) ([]orgRow, error) {
	data = strings.TrimPrefix(data, "\ufeff")
	if strings.TrimSpace(data) == "" {
		return nil, engine.InvalidCode("validation.finance.csv_empty", "csv", "il file è vuoto")
	}
	r := newOrgCSVReader(data, delim)
	head, err := r.Read()
	if err != nil {
		return nil, engine.InvalidCode("validation.finance.csv_header_unreadable", "csv", "intestazione non leggibile")
	}
	cols := map[int]string{}
	for i, h := range head {
		if f, ok := orgColumns[strings.ToLower(strings.TrimSpace(h))]; ok {
			cols[i] = f
		}
	}
	has := map[string]bool{}
	for _, f := range cols {
		has[f] = true
	}
	if !has["name"] {
		return nil, engine.Required("csv", "serve la colonna «nome»")
	}
	var out []orgRow
	line := 1
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		line++
		if err != nil {
			return nil, engine.InvalidParams("validation.finance.csv_row_unreadable", "csv", map[string]any{"row": line}, "riga %d non leggibile", line)
		}
		o, empty := orgRowOf(rec, cols, has, line)
		if !empty {
			out = append(out, o)
		}
		if len(out) > 5000 {
			return nil, engine.InvalidParams("validation.finance.csv_too_many_rows", "csv", map[string]any{"max": 5000}, "al massimo 5000 righe per file")
		}
	}
	if len(out) == 0 {
		return nil, engine.InvalidCode("validation.finance.csv_no_rows", "csv", "il file non ha righe")
	}
	return out, nil
}

// Parole del CSV per i tipi, in italiano o con il codice.
var kindWords = map[string]string{"società": "company", "societa": "company", "company": "company",
	"divisione": "division", "area": "division", "division": "division",
	"reparto": "department", "department": "department", "ufficio": "department",
	"programma": "program", "program": "program"}

// ImportOrg legge il CSV e, con apply = false, restituisce l'anteprima senza scrivere nulla;
// con apply = true (e lo stesso file, verificato con l'impronta) applica le righe valide
// solo se non ci sono errori. Le unità si riconoscono per codice (o per nome, senza codice
// e solo sotto lo stesso padre); il padre si indica con il codice (o il nome) di un'unità
// già presente o del file stesso.
func (s *Service) ImportOrg(ctx context.Context, tx pgx.Tx, a engine.Actor, data, delim, sha string, apply bool) (*OrgImportReport, error) {
	if err := requireOrgAdmin(a); err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(data))
	rep := &OrgImportReport{SHA256: hex.EncodeToString(sum[:]), Rows: []OrgImportRow{}}
	if apply && sha != rep.SHA256 {
		return nil, engine.InvalidCode("validation.finance.csv_changed_preview", "sha256", "il file è diverso da quello visto nell'anteprima: rifai l'anteprima")
	}
	rows, err := parseOrgCSV(data, delim)
	if err != nil {
		return nil, err
	}
	// Stato attuale: per codice e per nome.
	q := structuresql.New(tx)
	imp, err := newOrgImporter(ctx, q, rows)
	if err != nil {
		return nil, err
	}
	// Prima passata: validazione e riconoscimento. Le unità nuove hanno un id provvisorio.
	for _, p := range imp.plans {
		imp.planRow(p)
	}
	imp.resolveParents()
	imp.classify(rep)
	for _, p := range imp.plans {
		rep.Rows = append(rep.Rows, OrgImportRow{Line: p.row.line, Action: p.action, Code: p.row.code, Name: p.row.name, Parent: p.row.parent, Message: p.msg})
	}
	if !apply {
		return rep, nil
	}
	if rep.Errors > 0 {
		return rep, engine.InvalidParams("validation.finance.csv_rows_with_errors", "csv", map[string]any{"n": rep.Errors}, "ci sono %d righe con errori: correggi il file e rifai l'anteprima", rep.Errors)
	}
	if err := imp.write(ctx, q); err != nil {
		return nil, err
	}
	rep.Applied = true
	return rep, s.audTyped(ctx, tx, a, "org.import", "org_unit", "", orgImportAudit{SHA256: rep.SHA256, Create: rep.Create, Update: rep.Update})
}

// orgExist è un'unità già presente nell'organizzazione, come la vede l'importazione.
type orgExist struct {
	id, name, kind string
	code, parent   *string
	manager        *string
}

// orgPlan è l'esito dell'analisi di una riga del file: l'azione prevista, l'id (provvisorio se nuova) e i riferimenti risolti.
type orgPlan struct {
	row     orgRow
	action  string
	id      string
	known   *orgExist
	mgr, fr string
	msg     string
}

// orgImporter tiene lo stato dell'importazione dell'organizzazione: le unità presenti, le righe del file e le
// relazioni di padre ipotizzate a importazione finita.
type orgImporter struct {
	ctx                    context.Context
	q                      *structuresql.Queries
	byCode, byName         map[string]*orgExist
	plans                  []*orgPlan
	fileByCode, fileByName map[string]*orgPlan
	parentOf               map[string]string // id → id padre (stato finale ipotizzato)
	parents                map[*orgPlan]string
}

// newOrgImporter legge le unità attive per codice e per nome e prepara un piano per ogni riga del file.
func newOrgImporter(ctx context.Context, q *structuresql.Queries, rows []orgRow) (*orgImporter, error) {
	curRows, err := q.ActiveUnitsForImport(ctx)
	if err != nil {
		return nil, err
	}
	byCode, byName := map[string]*orgExist{}, map[string]*orgExist{}
	for _, r := range curRows {
		e := &orgExist{id: r.ID, name: r.Name, kind: r.Kind, code: r.Code, parent: r.ParentID, manager: r.ManagerID}
		if e.code != nil {
			byCode[strings.ToLower(*e.code)] = e
		}
		byName[strings.ToLower(e.name)] = e
	}
	plans := make([]*orgPlan, len(rows))
	for i, r := range rows {
		plans[i] = &orgPlan{row: r}
	}
	return &orgImporter{ctx: ctx, q: q, byCode: byCode, byName: byName, plans: plans,
		fileByCode: map[string]*orgPlan{}, fileByName: map[string]*orgPlan{}, parents: map[*orgPlan]string{}}, nil
}

// memberByEmail trova il membro attivo con l'email indicata.
func (imp *orgImporter) memberByEmail(email string) (string, bool) {
	id, err := imp.q.ActiveMemberByEmail(imp.ctx, &email)
	return id, err == nil
}

// planRow valida la riga (nome, tipo, ripetizioni nel file, responsabile e referente) e riconosce l'unità già presente; gli errori finiscono in p.msg.
func (imp *orgImporter) planRow(p *orgPlan) {
	r := p.row
	switch {
	case r.name == "":
		p.action, p.msg = "error", "manca il nome"
	case r.hasKind && r.kind != "" && kindWords[r.kind] == "":
		p.action, p.msg = "error", "tipo sconosciuto: "+r.kind
	}
	if p.action == "error" {
		return
	}
	if r.code != "" {
		if prev := imp.fileByCode[strings.ToLower(r.code)]; prev != nil {
			p.action, p.msg = "error", fmt.Sprintf("il codice %s è ripetuto (riga %d)", r.code, prev.row.line)
			return
		}
		p.known = imp.byCode[strings.ToLower(r.code)]
	} else {
		if prev := imp.fileByName[strings.ToLower(r.name)]; prev != nil {
			p.action, p.msg = "error", fmt.Sprintf("il nome %s è ripetuto (riga %d)", r.name, prev.row.line)
			return
		}
		p.known = imp.byName[strings.ToLower(r.name)]
	}
	if p.known != nil {
		p.id = p.known.id
	} else {
		p.id = db.NewID()
	}
	if r.code != "" {
		imp.fileByCode[strings.ToLower(r.code)] = p
	}
	imp.fileByName[strings.ToLower(r.name)] = p
	if r.hasManager && r.manager != "" {
		id, ok := imp.memberByEmail(r.manager)
		if !ok {
			p.action, p.msg = "error", "responsabile non trovato: "+r.manager
			return
		}
		p.mgr = id
	}
	if r.hasFinanceRef && r.financeRef != "" {
		id, ok := imp.memberByEmail(r.financeRef)
		if !ok {
			p.action, p.msg = "error", "referente non trovato: "+r.financeRef
			return
		}
		p.fr = id
	}
}

// resolveParentRef trova l'id dell'unità indicata come padre: nel file (se la riga è valida) o già presente, prima per codice e poi per nome.
func (imp *orgImporter) resolveParentRef(ref string) (string, bool) {
	k := strings.ToLower(ref)
	if p := imp.fileByCode[k]; p != nil && p.action != "error" {
		return p.id, true
	}
	if e := imp.byCode[k]; e != nil {
		return e.id, true
	}
	if p := imp.fileByName[k]; p != nil && p.action != "error" {
		return p.id, true
	}
	if e := imp.byName[k]; e != nil {
		return e.id, true
	}
	return "", false
}

// resolveParents risolve il padre di ogni riga (nel file o già presente) e segnala quelli che creerebbero un ciclo.
func (imp *orgImporter) resolveParents() {
	imp.parentOf = map[string]string{}
	for _, e := range imp.byCode {
		if e.parent != nil {
			imp.parentOf[e.id] = *e.parent
		}
	}
	for _, e := range imp.byName {
		if e.parent != nil {
			imp.parentOf[e.id] = *e.parent
		}
	}
	for _, p := range imp.plans {
		if p.action == "error" || !p.row.hasParent {
			continue
		}
		if p.row.parent == "" {
			delete(imp.parentOf, p.id)
			imp.parents[p] = ""
			continue
		}
		pid, ok := imp.resolveParentRef(p.row.parent)
		if !ok {
			p.action, p.msg = "error", "unità padre non trovata: "+p.row.parent
			continue
		}
		imp.parentOf[p.id] = pid
		imp.parents[p] = pid
	}
	for _, p := range imp.plans {
		if p.action == "error" || !p.row.hasParent {
			continue
		}
		seen := map[string]bool{p.id: true}
		for at := imp.parentOf[p.id]; at != ""; at = imp.parentOf[at] {
			if seen[at] {
				p.action, p.msg = "error", "il padre indicato crea un ciclo"
				break
			}
			seen[at] = true
		}
	}
}

// changed dice se la riga cambia qualcosa dell'unità già presente (nome, tipo, padre, responsabile, referente).
func (imp *orgImporter) changed(p *orgPlan) bool {
	changed := p.row.name != p.known.name
	if p.row.hasKind && p.row.kind != "" && kindWords[p.row.kind] != p.known.kind {
		changed = true
	}
	if pid, ok := imp.parents[p]; ok {
		cur := ""
		if p.known.parent != nil {
			cur = *p.known.parent
		}
		if pid != cur {
			changed = true
		}
	}
	if p.mgr != "" && (p.known.manager == nil || *p.known.manager != p.mgr) {
		changed = true
	}
	if p.fr != "" {
		changed = true
	}
	return changed
}

// classify assegna a ogni riga valida l'azione (crea, aggiorna, invariata) e conta nel rapporto azioni ed errori.
func (imp *orgImporter) classify(rep *OrgImportReport) {
	for _, p := range imp.plans {
		if p.action == "error" {
			rep.Errors++
			continue
		}
		switch {
		case p.known == nil:
			p.action = "create"
		case imp.changed(p):
			p.action = "update"
		default:
			p.action = "unchanged"
		}
		switch p.action {
		case "create":
			rep.Create++
		case "update":
			rep.Update++
		default:
			rep.Unchanged++
		}
	}
}

// write applica le righe: prima si creano e aggiornano le unità (senza padre), poi i padri, poi i referenti della finanza.
func (imp *orgImporter) write(ctx context.Context, q *structuresql.Queries) error {
	for _, p := range imp.plans {
		kind := "department"
		if p.row.kind != "" {
			kind = kindWords[p.row.kind]
		}
		switch p.action {
		case "create":
			if err := q.ImportCreateUnit(ctx, structuresql.ImportCreateUnitParams{ID: p.id, Name: p.row.name, Kind: kind,
				Code: emptyToNil(&p.row.code), ManagerID: emptyToNil(&p.mgr)}); err != nil {
				if isUnique(err) {
					return engine.Duplicate("csv", "riga %d: il codice è già usato", p.row.line)
				}
				return err
			}
		case "update":
			if err := q.ImportUpdateUnit(ctx, structuresql.ImportUpdateUnitParams{ID: p.id, Name: p.row.name,
				SetKind: p.row.hasKind && p.row.kind != "", NewKind: kind, NewCode: p.row.code, NewManager: p.mgr}); err != nil {
				return err
			}
		}
	}
	// I padri: si applicano in ordine di profondità per non far scattare il controllo dei cicli
	// su uno stato intermedio (il risultato finale è già verificato aciclico).
	for _, p := range imp.plans {
		if pid, ok := imp.parents[p]; ok && (p.action == "create" || p.action == "update") {
			if err := q.ImportSetParent(ctx, structuresql.ImportSetParentParams{ID: p.id, ParentID: emptyToNil(&pid)}); err != nil {
				return engine.InvalidParams("validation.finance.csv_row_error", "csv", map[string]any{"row": p.row.line, "detail": err.Error()}, "riga %d: %v", p.row.line, err)
			}
		}
	}
	for _, p := range imp.plans {
		if p.fr != "" {
			if err := q.ImportMarkFinanceRef(ctx, structuresql.ImportMarkFinanceRefParams{UnitID: p.id, MemberID: p.fr}); err != nil {
				return err
			}
		}
	}
	return nil
}
