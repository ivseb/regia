package knowledge

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/engine"
	"regia/internal/modules/knowledge/internal/knowledgesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Spazi di documentazione (spaces.kind = knowledge). Accesso:
//   - aperto: si legge con element.read, si scrive con element.write; i ruoli assegnati sullo
//     spazio aggiungono lettura o scrittura a chi non le ha nel tenant;
//   - riservato: solo i ruoli assegnati sullo spazio (persone o gruppi) e l'amministratore.
// Lo amministra (nome, accesso, ruoli, template) il responsabile dello spazio o un
// amministratore del tenant.

// Rights sono i diritti dell'attore su uno spazio di documentazione.
type Rights struct {
	Read   bool `json:"read"`
	Write  bool `json:"write"`
	Manage bool `json:"manage"`
}

// Space è uno spazio di documentazione.
type Space struct {
	ID          string     `json:"id"`
	Key         string     `json:"key"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Access      string     `json:"access"` // open | restricted
	LeadID      *string    `json:"lead_id"`
	Lead        string     `json:"lead"`
	Pages       int        `json:"pages"`
	UpdatedAt   *time.Time `json:"updated_at"`
	Rights      Rights     `json:"rights"`
	// Archived: lo spazio è archiviato. Non compare più
	// nell'elenco, le sue pagine restano leggibili da chi le vedeva e si può ripristinare.
	Archived bool `json:"archived"`
}

var spaceKeyRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,19}$`)

// spaceOf compone lo spazio dalla riga letta; i diritti dipendono dall'attore.
func spaceOf(actor engine.Actor, r knowledgesql.SpaceByKeyRow) *Space {
	sp := &Space{ID: r.ID, Key: r.Key, Name: r.Name, Description: r.Description, Access: r.Access, LeadID: r.LeadID, Lead: r.Lead,
		Pages: int(r.Pages), UpdatedAt: r.UpdatedAt, Archived: r.Archived}
	sp.Rights = rightsOf(actor, sp.Access == "restricted", r.Permissions, sp.LeadID)
	return sp
}

// rightsOf: stessa regola di engine.Rights, più l'amministrazione dello spazio.
func rightsOf(actor engine.Actor, restricted bool, perms []string, lead *string) Rights {
	admin := actor.Has("*") || slices.Contains(perms, "*")
	read := admin || slices.Contains(perms, "element.read") || slices.Contains(perms, "element.write") || (!restricted && actor.Has("element.read"))
	write := admin || slices.Contains(perms, "element.write") || (!restricted && actor.Has("element.write"))
	manage := admin || actor.Has("tenant.admin") || (lead != nil && *lead == actor.MemberID && actor.MemberID != "")
	return Rights{Read: read, Write: write, Manage: manage}
}

// Spaces elenca gli spazi di documentazione che l'attore può leggere o amministrare.
func (s *Service) Spaces(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Space, error) {
	rows, err := knowledgesql.New(tx).ListSpaces(ctx, sqlval.OptionalString(actor.MemberID))
	if err != nil {
		return nil, err
	}
	out := []Space{}
	for _, r := range rows {
		sp := spaceOf(actor, knowledgesql.SpaceByKeyRow(r))
		if sp.Rights.Read || sp.Rights.Manage {
			if !sp.Rights.Read {
				sp.Pages, sp.UpdatedAt = 0, nil
			}
			out = append(out, *sp)
		}
	}
	return out, nil
}

// ArchivedSpaces elenca gli spazi archiviati che l'attore amministra (per ripristinarli).
func (s *Service) ArchivedSpaces(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Space, error) {
	rows, err := knowledgesql.New(tx).ArchivedSpaces(ctx, sqlval.OptionalString(actor.MemberID))
	if err != nil {
		return nil, err
	}
	out := []Space{}
	for _, r := range rows {
		if sp := spaceOf(actor, knowledgesql.SpaceByKeyRow(r)); sp.Rights.Manage {
			out = append(out, *sp)
		}
	}
	return out, nil
}

// space trova lo spazio per chiave con i diritti dell'attore. Chi non può né leggerlo né
// amministrarlo riceve ErrNotFound (l'esistenza non si rivela).
func (s *Service) space(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Space, error) {
	row, err := knowledgesql.New(tx).SpaceByKey(ctx, knowledgesql.SpaceByKeyParams{MemberID: sqlval.OptionalString(actor.MemberID),
		Key: strings.ToUpper(strings.TrimSpace(key))})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	sp := spaceOf(actor, row)
	if !sp.Rights.Read && !sp.Rights.Manage {
		return nil, engine.ErrNotFound
	}
	return sp, nil
}

// readableSpace: come space, ma serve la lettura.
func (s *Service) readableSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) (*Space, error) {
	sp, err := s.space(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Read {
		return nil, engine.ErrForbidden
	}
	return sp, nil
}

// SpaceInput crea o modifica uno spazio.
type SpaceInput struct {
	Key         string  `json:"key"`
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Access      *string `json:"access"`
	LeadID      *string `json:"lead_id"`
	// Archived archivia (true) o ripristina (false) lo spazio: chi lo amministra.
	Archived *bool `json:"archived"`
}

// CreateSpace crea uno spazio di documentazione. Serve element.write (o l'amministrazione del
// tenant); chi lo crea ne diventa responsabile e riceve il ruolo Editor sullo spazio.
func (s *Service) CreateSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, in SpaceInput) (*Space, error) {
	if !actor.Has("element.write") && !actor.Has("tenant.admin") {
		return nil, engine.ErrForbidden
	}
	key := strings.ToUpper(strings.TrimSpace(in.Key))
	if !spaceKeyRe.MatchString(key) {
		return nil, engine.TooLong("key", 20, "la chiave è fatta di maiuscole e cifre, inizia con una lettera, al massimo 20 caratteri (es. DOC)")
	}
	if engine.ReservedSpaceKey(key) {
		return nil, engine.InvalidParams("validation.space_key_reserved", "key", map[string]any{"key": key}, "la chiave %s è riservata alle chiavi di un tipo di elemento", key)
	}
	if in.Name == nil || strings.TrimSpace(*in.Name) == "" {
		return nil, engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	access := "open"
	if in.Access != nil {
		access = *in.Access
	}
	if access != "open" && access != "restricted" {
		return nil, engine.InvalidCode("validation.knowledge.space_access", "access", "accesso: open o restricted")
	}
	desc := ""
	if in.Description != nil {
		desc = strings.TrimSpace(*in.Description)
	}
	id := db.NewID()
	q := knowledgesql.New(tx)
	err := q.InsertSpace(ctx, knowledgesql.InsertSpaceParams{ID: id, Key: key, Name: strings.TrimSpace(*in.Name), Description: desc,
		LeadID: sqlval.OptionalString(actor.MemberID), Access: access})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return nil, engine.Duplicate("key", "la chiave %s è già usata da un altro spazio", key)
	}
	if err != nil {
		return nil, err
	}
	if err := q.AttachPageType(ctx, knowledgesql.AttachPageTypeParams{SpaceID: id, TypeKey: TypePage}); err != nil {
		return nil, err
	}
	if actor.MemberID != "" {
		if err := q.AssignEditor(ctx, knowledgesql.AssignEditorParams{ID: db.NewID(), MemberID: actor.MemberID, SpaceID: id}); err != nil {
			return nil, err
		}
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "kb.space.create", EntityType: "space", EntityID: id,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		Key    string `json:"key"`
		Access string `json:"access"`
	}{key, access}); err != nil {
		return nil, err
	}
	return s.space(ctx, tx, actor, key)
}

// UpdateSpace modifica nome, descrizione, accesso e responsabile.
func (s *Service) UpdateSpace(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, in SpaceInput) (*Space, error) {
	sp, err := s.space(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Manage {
		return nil, engine.ErrForbidden
	}
	if in.Access != nil && *in.Access != "open" && *in.Access != "restricted" {
		return nil, engine.InvalidCode("validation.knowledge.space_access", "access", "accesso: open o restricted")
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) == "" {
		return nil, engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	q := knowledgesql.New(tx)
	if in.LeadID != nil && *in.LeadID != "" {
		ok, err := q.ActiveMemberExists(ctx, *in.LeadID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, engine.InvalidCode("validation.member_not_found", "lead_id", "membro inesistente")
		}
	}
	var name *string
	if in.Name != nil {
		n := strings.TrimSpace(*in.Name)
		name = &n
	}
	if err := q.UpdateSpace(ctx, knowledgesql.UpdateSpaceParams{ID: sp.ID, Name: name, Description: in.Description, Access: in.Access,
		SetLead: in.LeadID != nil, LeadID: sqlval.Deref(in.LeadID), Archived: in.Archived}); err != nil {
		return nil, err
	}
	payload := spaceUpdatePayload{Access: in.Access}
	if in.Archived != nil && *in.Archived != sp.Archived {
		payload.Archived = in.Archived
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "kb.space.update", EntityType: "space", EntityID: sp.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, payload); err != nil {
		return nil, err
	}
	return s.space(ctx, tx, actor, sp.Key)
}

// spaceUpdatePayload riporta solo ciò che è cambiato: i campi assenti restano fuori dal registro.
type spaceUpdatePayload struct {
	Access   *string `json:"access,omitempty"`
	Archived *bool   `json:"archived,omitempty"`
}

// AccessEntry è un ruolo assegnato sullo spazio.
type AccessEntry struct {
	ID       string  `json:"id"`
	RoleKey  string  `json:"role_key"`
	RoleName string  `json:"role_name"`
	Level    string  `json:"level"` // write | read | none
	MemberID *string `json:"member_id"`
	GroupID  *string `json:"group_id"`
	Name     string  `json:"name"`
}

// Access elenca i ruoli assegnati sullo spazio.
func (s *Service) Access(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string) ([]AccessEntry, error) {
	sp, err := s.space(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	rows, err := knowledgesql.New(tx).SpaceAccess(ctx, sp.ID)
	if err != nil {
		return nil, err
	}
	out := make([]AccessEntry, len(rows))
	for i, r := range rows {
		out[i] = AccessEntry(r)
	}
	return out, nil
}

// GrantInput assegna un ruolo sullo spazio a una persona o a un gruppo.
type GrantInput struct {
	Role     string `json:"role"` // chiave del ruolo: viewer (lettura), editor (scrittura) o altro
	MemberID string `json:"member_id"`
	GroupID  string `json:"group_id"`
}

// Grant assegna il ruolo (idempotente).
func (s *Service) Grant(ctx context.Context, tx pgx.Tx, actor engine.Actor, key string, in GrantInput) ([]AccessEntry, error) {
	sp, err := s.space(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Manage {
		return nil, engine.ErrForbidden
	}
	if (in.MemberID == "") == (in.GroupID == "") {
		return nil, engine.Required("member_id", "indica una persona o un gruppo")
	}
	q := knowledgesql.New(tx)
	role, err := q.RoleByRef(ctx, in.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.InvalidCode("validation.role_not_found", "role", "ruolo inesistente")
	}
	if err != nil {
		return nil, err
	}
	if slices.Contains(role.Permissions, "*") {
		return nil, engine.InvalidCode("validation.knowledge.role_admin_not_assignable", "role", "il ruolo di amministratore del tenant non si assegna su uno spazio")
	}
	if !slices.Contains(role.Permissions, "element.read") && !slices.Contains(role.Permissions, "element.write") {
		return nil, engine.InvalidCode("validation.knowledge.role_no_access", "role", "il ruolo non concede né lettura né scrittura degli elementi")
	}
	var ok bool
	if in.MemberID != "" {
		ok, err = q.ActiveMemberExists(ctx, in.MemberID)
	} else {
		ok, err = q.GroupExists(ctx, in.GroupID)
	}
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, engine.NotFound("member_id", "", "persona o gruppo inesistente")
	}
	exists, err := q.SpaceGrantExists(ctx, knowledgesql.SpaceGrantExistsParams{SpaceID: sp.ID, RoleID: role.ID, MemberID: in.MemberID, GroupID: in.GroupID})
	if err != nil {
		return nil, err
	}
	if !exists {
		id := db.NewID()
		if err := q.InsertSpaceGrant(ctx, knowledgesql.InsertSpaceGrantParams{ID: id, RoleID: role.ID, MemberID: sqlval.OptionalString(in.MemberID),
			GroupID: sqlval.OptionalString(in.GroupID), SpaceID: sp.ID}); err != nil {
			return nil, err
		}
		if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "kb.space.grant", EntityType: "space", EntityID: sp.ID,
			ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
			AssignmentID string `json:"assignment_id"`
			RoleID       string `json:"role_id"`
			MemberID     string `json:"member_id"`
			GroupID      string `json:"group_id"`
		}{id, role.ID, in.MemberID, in.GroupID}); err != nil {
			return nil, err
		}
	}
	return s.Access(ctx, tx, actor, key)
}

// Revoke toglie un ruolo assegnato sullo spazio.
func (s *Service) Revoke(ctx context.Context, tx pgx.Tx, actor engine.Actor, key, assignmentID string) ([]AccessEntry, error) {
	sp, err := s.space(ctx, tx, actor, key)
	if err != nil {
		return nil, err
	}
	if !sp.Rights.Manage {
		return nil, engine.ErrForbidden
	}
	removed, err := knowledgesql.New(tx).RevokeSpaceGrant(ctx, knowledgesql.RevokeSpaceGrantParams{ID: assignmentID, SpaceID: sp.ID})
	if err != nil {
		return nil, err
	}
	if removed == 0 {
		return nil, engine.ErrNotFound
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "kb.space.revoke", EntityType: "space", EntityID: sp.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		AssignmentID string `json:"assignment_id"`
	}{assignmentID}); err != nil {
		return nil, err
	}
	return s.Access(ctx, tx, actor, key)
}
