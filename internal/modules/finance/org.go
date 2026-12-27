package finance

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Organizzazione: albero delle unità, persone con un ruolo
// nell'unità (responsabile, referente finanziario, membro), ricerca e import CSV con
// anteprima. La struttura la legge ogni membro (serve a indicare l'unità richiedente);
// la modificano chi amministra e il gestore dell'area Organizzazione (org_access.go).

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
	check, err := s.startOrgChange(ctx, tx, a)
	if err != nil {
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
	if err := check(); err != nil {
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
	check, err := s.startOrgChange(ctx, tx, a)
	if err != nil {
		return nil, err
	}
	if err := checkUnitAccess(a, in); err != nil {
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
		if err := check(); err != nil {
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
	check, err := s.startOrgChange(ctx, tx, a)
	if err != nil {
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
	if err := check(); err != nil {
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

// OrgMember è una persona di un'unità organizzativa con il suo ruolo in quell'unità.
type OrgMember struct {
	MemberID string `json:"member_id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}

// OrgUnitMembers elenca le persone di un'unità organizzativa; vuoto, mai nil, in caso di errore.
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
	check, err := s.startOrgChange(ctx, tx, a)
	if err != nil {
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
	if err := check(); err != nil {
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

// RemoveOrgMember toglie una persona da un'unità e, se ne era il responsabile, svuota il responsabile dell'unità; la fa chi gestisce l'organigramma.
func (s *Service) RemoveOrgMember(ctx context.Context, tx pgx.Tx, a engine.Actor, unitID, memberID string) error {
	check, err := s.startOrgChange(ctx, tx, a)
	if err != nil {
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
	if err := check(); err != nil {
		return err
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

// Person è una persona con le unità organizzative a cui appartiene.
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
