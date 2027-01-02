package admin

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
	"regia/internal/platform/db"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ValidID dice se s ha la forma di un identificativo (evita errori di sintassi in SQL).
func ValidID(s string) bool { return uuidRe.MatchString(s) }

func ids(v []string) ([]string, error) {
	out := []string{}
	for _, s := range v {
		if s == "" {
			continue
		}
		if !ValidID(s) {
			return nil, ErrNotFound
		}
		out = append(out, s)
	}
	return out, nil
}

// Ref è un riferimento con nome (gruppo, team).
type Ref struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	System bool   `json:"system,omitempty"`
	// ExpiresAt: scadenza dell'appartenenza al gruppo (solo per i gruppi del membro).
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

// RoleGrant è un ruolo del membro: diretto (AssignmentID) o tramite un gruppo (ViaGroup).
type RoleGrant struct {
	ID           string  `json:"id"`
	Name         string  `json:"name"`
	Key          *string `json:"key"`
	AssignmentID string  `json:"assignment_id"`
	ViaGroup     *string `json:"via_group"`
	Admin        bool    `json:"admin"`
	// ExpiresAt: scadenza dell'assegnazione diretta (revisione degli accessi, review.go).
	ExpiresAt *time.Time `json:"expires_at"`
}

// Member è una riga dell'elenco dei membri.
// MemberUnit è un'unità di cui la persona fa parte.
type MemberUnit struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Primary bool   `json:"primary"`
}

// Member è una persona dell'organizzazione come la vede chi amministra: stato, metodo di accesso (password, SSO, MFA), ruoli, gruppi e unità, e chi l'ha creata (Origin).
type Member struct {
	ID          string      `json:"id"`
	DisplayName string      `json:"display_name"`
	Email       string      `json:"email"`
	Type        string      `json:"member_type"`
	Status      string      `json:"status"`
	HasAccount  bool        `json:"has_account"`
	LastLoginAt *time.Time  `json:"last_login_at"`
	HasPassword bool        `json:"has_password"`
	SSO         bool        `json:"sso"`
	MFA         bool        `json:"mfa"`
	Admin       bool        `json:"admin"`
	Roles       []RoleGrant `json:"roles"`
	Groups      []Ref       `json:"groups"`
	// Units: le unità di cui la persona fa parte oggi, la principale per prima.
	Units []MemberUnit `json:"units"`
	// Origin: chi ha creato il membro (admin | oidc | scim).
	Origin string `json:"origin"`
	// SuspendedSource: chi ha deciso la sospensione (admin | idp), solo se sospeso.
	SuspendedSource *string `json:"suspended_source"`
	// OnlyViewer: l'unico ruolo è «Lettore» assegnato direttamente (il vecchio default degli inviti).
	OnlyViewer bool `json:"only_viewer"`
	// InviteExpiresAt: invito ancora valido (solo per i membri "invited").
	InviteExpiresAt *time.Time `json:"invite_expires_at"`
	// AccessUntil: scadenza dell'accesso all'organizzazione (nessuna = senza scadenza).
	AccessUntil *time.Time `json:"access_until"`
	CreatedAt   time.Time  `json:"created_at"`
	// Solo nel dettaglio.
	Sessions int `json:"sessions"`
	Tokens   int `json:"tokens"`
	// OtherTenants: l'account vale anche altrove (password e MFA non si reimpostano da qui).
	OtherTenants bool `json:"other_tenants"`
}

// memberFields sono le colonne dell'elenco e del dettaglio di un membro, uguali nelle due query.
type memberFields struct {
	ID              string
	DisplayName     string
	Email           string
	MemberType      string
	Status          string
	HasAccount      bool
	LastLoginAt     *time.Time
	HasPassword     bool
	Sso             bool
	Mfa             bool
	Roles           []byte
	Groups          []byte
	Units           []byte
	InviteExpiresAt *time.Time
	CreatedAt       time.Time
	Origin          string
	SuspendedSource *string
	AccessUntil     *time.Time
}

func newMember(f memberFields) Member {
	m := Member{ID: f.ID, DisplayName: f.DisplayName, Email: f.Email, Type: f.MemberType, Status: f.Status,
		HasAccount: f.HasAccount, LastLoginAt: f.LastLoginAt, HasPassword: f.HasPassword, SSO: f.Sso, MFA: f.Mfa,
		InviteExpiresAt: f.InviteExpiresAt, CreatedAt: f.CreatedAt, Origin: f.Origin, SuspendedSource: f.SuspendedSource, AccessUntil: f.AccessUntil}
	_ = json.Unmarshal(f.Roles, &m.Roles)
	_ = json.Unmarshal(f.Groups, &m.Groups)
	_ = json.Unmarshal(f.Units, &m.Units)
	for _, r := range m.Roles {
		if r.Admin {
			m.Admin = true
		}
	}
	m.OnlyViewer = len(m.Roles) == 1 && m.Roles[0].ViaGroup == nil && m.Roles[0].Key != nil && *m.Roles[0].Key == "viewer"
	return m
}

// MembersShown è quante persone dà al massimo l'elenco: oltre, la risposta dice che ce ne sono altre.
const MembersShown = 1000

// NoGroup, come valore del filtro dei gruppi, chiede chi non è in nessun gruppo.
const NoGroup = "none"

// MemberFilter restringe l'elenco delle persone; un campo vuoto non filtra.
type MemberFilter struct {
	Q      string // nome o email
	Unit   string // reparto, con ciò che gli sta sotto
	Group  string // gruppo, oppure NoGroup
	Status string // active | invited | suspended
	Sort   string // name (se vuoto) | unit | last_login
	Desc   bool
}

// params valida il filtro e lo traduce per la query.
func (f MemberFilter) params() (membersql.ListMembersParams, error) {
	arg := membersql.ListMembersParams{MaxRows: MembersShown + 1, NoGroup: f.Group == NoGroup, Sort: cmp.Or(f.Sort, "name"), Descending: f.Desc,
		Pattern: "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.TrimSpace(f.Q)) + "%"}
	if f.Unit != "" {
		if !ValidID(f.Unit) {
			return arg, ErrNotFound
		}
		arg.UnitID = &f.Unit
	}
	if f.Group != "" && f.Group != NoGroup {
		if !ValidID(f.Group) {
			return arg, ErrNotFound
		}
		arg.GroupID = &f.Group
	}
	if f.Status != "" {
		arg.Status = &f.Status
	}
	if !slices.Contains([]string{"name", "unit", "last_login"}, arg.Sort) {
		return arg, invalid("sort", "ordinamento sconosciuto")
	}
	return arg, nil
}

// ListMembers elenca i membri (non anonimizzati) che passano il filtro; more dice se ce ne sono oltre quelli dati.
func (s *Service) ListMembers(ctx context.Context, tenantID string, f MemberFilter) (out []Member, more bool, err error) {
	out = []Member{}
	arg, err := f.params()
	if err != nil {
		return nil, false, err
	}
	err = s.read(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := membersql.New(tx).ListMembers(ctx, arg)
		if err != nil {
			return err
		}
		if more = len(rows) > MembersShown; more {
			rows = rows[:MembersShown]
		}
		for _, r := range rows {
			out = append(out, newMember(memberFields(r)))
		}
		return nil
	})
	return out, more, err
}

// GetMember restituisce un membro con sessioni e token aperti.
func (s *Service) GetMember(ctx context.Context, tenantID, id string) (*Member, error) {
	if !ValidID(id) {
		return nil, ErrNotFound
	}
	var m Member
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		r, err := q.GetMember(ctx, id)
		if err != nil {
			return notFound(err)
		}
		m = newMember(memberFields(r))
		usage, err := q.MemberUsage(ctx, id)
		m.Sessions, m.Tokens, m.OtherTenants = int(usage.Sessions), int(usage.Tokens), usage.OtherTenants
		return err
	})
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// NewMember è un invito o una creazione diretta.
type NewMember struct {
	Email    string   `json:"email"`
	Name     string   `json:"display_name"`
	Type     string   `json:"member_type"` // standard | requester
	Mode     string   `json:"mode"`        // invite | create
	RoleIDs  []string `json:"role_ids"`
	GroupIDs []string `json:"group_ids"`
	// AccessUntil: scadenza dell'accesso (facoltativa), per esempio per un consulente esterno.
	AccessUntil *time.Time `json:"access_until"`
	// SupplierID: la persona è del fornitore indicato (tipo «supplier»). Non arriva dal JSON:
	// la imposta solo l'API dei fornitori (internal/api/suppliers/suppliers.go).
	SupplierID string `json:"-"`
}

// Link è un link monouso da consegnare alla persona (copiandolo, o per email).
type Link struct {
	Kind      string    `json:"kind"` // invite | password
	Token     string    `json:"-"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Created è l'esito di un invito o di una creazione.
type Created struct {
	MemberID   string `json:"member_id"`
	NewAccount bool   `json:"new_account"`
	Link       *Link  `json:"link,omitempty"`
}

// memberCreatedPayload è il registro dell'invito o della creazione diretta di una persona.
type memberCreatedPayload struct {
	MemberType  string     `json:"member_type"`
	Roles       []string   `json:"roles"`
	Groups      []string   `json:"groups"`
	NewAccount  bool       `json:"new_account"`
	Account     string     `json:"account"`
	AccessUntil *time.Time `json:"access_until"`
	Supplier    string     `json:"supplier"`
}

// typeChange è il passaggio di tipo di un membro, per il registro.
type typeChange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// memberUpdatedPayload è il registro della modifica di nome o tipo di un membro.
type memberUpdatedPayload struct {
	DisplayName bool        `json:"display_name,omitempty"`
	MemberType  *typeChange `json:"member_type,omitempty"`
}

// memberNewInput è l'invito o la creazione già controllati.
type memberNewInput struct {
	email, name       string
	typ               string
	roleIDs, groupIDs []string
}

// checkNewMember valida l'invito o la creazione e ne restituisce i dati puliti.
func checkNewMember(in *NewMember) (memberNewInput, error) {
	var out memberNewInput
	addr, err := mail.ParseAddress(strings.TrimSpace(in.Email))
	if err != nil || addr.Address != strings.TrimSpace(in.Email) || len(addr.Address) > 254 {
		return out, invalid("email", "indirizzo email non valido")
	}
	out.email = strings.ToLower(addr.Address)
	out.name = cleanName(in.Name, 120)
	if out.name == "" {
		out.name = out.email[:strings.IndexByte(out.email, '@')]
	}
	if in.Type == "" {
		in.Type = "standard"
	}
	if in.SupplierID != "" {
		in.Type = "supplier"
		// Un fornitore non riceve ruoli né gruppi: vede solo il perimetro del suo fornitore.
		if len(in.RoleIDs) > 0 || len(in.GroupIDs) > 0 {
			return out, invalid("role_ids", "una persona del fornitore non riceve ruoli né gruppi")
		}
	} else if in.Type != "standard" && in.Type != "requester" {
		return out, invalid("member_type", "tipo di membro non valido: membro o richiedente del portale")
	}
	if in.Mode != "invite" && in.Mode != "create" {
		return out, invalid("mode", "scegli se invitare o creare direttamente")
	}
	out.typ = in.Type
	if out.roleIDs, err = ids(in.RoleIDs); err != nil {
		return out, invalid("role_ids", "ruolo inesistente")
	}
	if out.groupIDs, err = ids(in.GroupIDs); err != nil {
		return out, invalid("group_ids", "gruppo inesistente")
	}
	if in.AccessUntil != nil {
		if err := checkExpiry("access_until", *in.AccessUntil); err != nil {
			return out, err
		}
	}
	return out, nil
}

// AddMember invita (stato "invited" fino all'accettazione) o crea direttamente (attivo
// subito) una persona. Un account con la stessa email si riusa: password e identità
// restano quelle che ha. Per un account nuovo creato direttamente il link serve a
// scegliere la password (salvo modalità solo SSO).
func (s *Service) AddMember(ctx context.Context, a Actor, in NewMember) (*Created, error) {
	v, err := checkNewMember(&in)
	if err != nil {
		return nil, err
	}
	out := &Created{MemberID: db.NewID()}
	err = s.tx(ctx, a, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		accountID, err := accountForNewMember(ctx, q, v, out)
		if err != nil {
			return err
		}
		status := "active"
		if in.Mode == "invite" {
			status = "invited"
		}
		if err := q.InsertMember(ctx, membersql.InsertMemberParams{ID: out.MemberID, AccountID: accountID, DisplayName: v.name, Email: v.email,
			MemberType: v.typ, Status: status, AccessUntil: in.AccessUntil, SetBy: setBy(a, in.AccessUntil)}); err != nil {
			if isUnique(err) {
				return conflict("member.exists", "questa persona è già membro dell'organizzazione")
			}
			return err
		}
		if err := joinNewMember(ctx, q, out.MemberID, in.SupplierID, v.groupIDs); err != nil {
			return err
		}
		roleIDs, err := grantNewMemberRoles(ctx, tx, a, out.MemberID, v)
		if err != nil {
			return err
		}
		switch {
		case in.Mode == "invite":
			if out.Link, err = s.newInvitation(ctx, tx, a, out.MemberID, out.NewAccount); err != nil {
				return err
			}
		case out.NewAccount && !s.opts.PasswordOff():
			if out.Link, err = s.newReset(ctx, tx, a, accountID); err != nil {
				return err
			}
		}
		action := "member.create"
		if in.Mode == "invite" {
			action = "member.invite"
		}
		return a.audit(ctx, tx, action, "member", out.MemberID, memberCreatedPayload{MemberType: v.typ, Roles: roleIDs, Groups: v.groupIDs,
			NewAccount: out.NewAccount, Account: accountID, AccessUntil: in.AccessUntil, Supplier: in.SupplierID})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// accountForNewMember riusa l'account con la stessa email (se non è già membro) o ne crea uno.
func accountForNewMember(ctx context.Context, q *membersql.Queries, v memberNewInput, out *Created) (string, error) {
	accountID, err := q.AccountIDByEmail(ctx, v.email)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		accountID, out.NewAccount = db.NewID(), true
		if err := q.InsertAccount(ctx, membersql.InsertAccountParams{ID: accountID, Email: v.email, DisplayName: v.name}); err != nil {
			if isUnique(err) {
				// Un'altra richiesta, nello stesso istante, ha creato la stessa persona.
				return "", conflict("member.exists", "questa persona è già membro dell'organizzazione")
			}
			return "", err
		}
	case err != nil:
		return "", err
	default:
		status, err := q.MemberStatusByAccount(ctx, accountID)
		if err == nil {
			if status == "invited" {
				return "", conflict("member.already_invited", "questa persona è già stata invitata: rinnova l'invito dal suo profilo")
			}
			return "", conflict("member.exists", "questa persona è già membro dell'organizzazione")
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", err
		}
	}
	return accountID, nil
}

// joinNewMember mette la persona nell'unità del fornitore oppure nei gruppi (compreso «tutti i membri»).
func joinNewMember(ctx context.Context, q *membersql.Queries, memberID, supplierID string, groupIDs []string) error {
	if supplierID != "" {
		// Niente gruppo «tutti i membri»: comunicazioni e visibilità per gruppo non arrivano al fornitore.
		n, err := q.InsertSupplierMember(ctx, membersql.InsertSupplierMemberParams{SupplierID: supplierID, MemberID: memberID})
		if err != nil {
			return err
		}
		if n == 0 {
			return invalid("supplier_id", "fornitore inesistente")
		}
		return nil
	}
	n, err := q.InsertNewMemberGroups(ctx, membersql.InsertNewMemberGroupsParams{MemberID: memberID, GroupIds: groupIDs})
	if err != nil {
		return err
	}
	if int(n) < len(groupIDs) {
		return invalid("group_ids", "gruppo inesistente")
	}
	return nil
}

// grantNewMemberRoles controlla che chi agisce possa dare ruoli e gruppi e assegna i ruoli; restituisce quelli dati.
func grantNewMemberRoles(ctx context.Context, tx pgx.Tx, a Actor, memberID string, v memberNewInput) ([]string, error) {
	q := membersql.New(tx)
	roleIDs := v.roleIDs
	if len(roleIDs) == 0 && v.typ == "requester" {
		// Senza scelta il richiedente del portale ha il suo ruolo. Un membro standard riceve solo gli
		// accessi che vengono da gruppi e appartenenze.
		var err error
		if roleIDs, err = q.RequesterRoleIDs(ctx); err != nil {
			return nil, err
		}
	}
	perms, err := invitationRolePermissions(ctx, tx, roleIDs)
	if err != nil {
		return nil, err
	}
	if err := a.canGrant(ctx, tx, perms); err != nil {
		return nil, err
	}
	if err := a.canGrantGroups(ctx, tx, v.groupIDs); err != nil {
		return nil, err
	}
	if err := checkManualGroups(ctx, tx, v.groupIDs); err != nil {
		return nil, err
	}
	for _, r := range roleIDs {
		if err := q.InsertMemberRole(ctx, membersql.InsertMemberRoleParams{ID: db.NewID(), RoleID: r, MemberID: memberID}); err != nil {
			if isFK(err) {
				return nil, invalid("role_ids", "ruolo inesistente")
			}
			return nil, err
		}
	}
	return roleIDs, nil
}

// UpdateMember cambia nome visualizzato e tipo. Passando a richiedente del portale i ruoli
// diretti diventano "Richiedente (portale)"; tornando membro pieno quel ruolo si toglie e
// non se ne aggiunge nessuno (niente "Lettore" per default). I ruoli dati dai gruppi restano.
func (s *Service) UpdateMember(ctx context.Context, a Actor, id string, name *string, typ *string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		cur, err := q.MemberTypeForUpdate(ctx, id)
		if err != nil {
			return notFound(err)
		}
		var payload memberUpdatedPayload
		if name != nil {
			n := cleanName(*name, 120)
			if n == "" {
				return invalid("display_name", "serve un nome")
			}
			if err := q.RenameMember(ctx, membersql.RenameMemberParams{ID: id, DisplayName: n}); err != nil {
				return err
			}
			payload.DisplayName = true
		}
		if typ != nil && *typ != cur.MemberType {
			if err := changeMemberType(ctx, tx, a, id, *typ); err != nil {
				return err
			}
			payload.MemberType = &typeChange{From: cur.MemberType, To: *typ}
		}
		if payload == (memberUpdatedPayload{}) {
			return nil
		}
		return a.audit(ctx, tx, "member.update", "member", id, payload)
	})
}

// changeMemberType porta il membro al tipo indicato e riallinea i suoi ruoli diretti.
func changeMemberType(ctx context.Context, tx pgx.Tx, a Actor, id, typ string) error {
	q := membersql.New(tx)
	if typ != "standard" && typ != "requester" {
		return invalid("member_type", "tipo di membro non valido: membro o richiedente del portale")
	}
	if err := a.canActOn(ctx, tx, id); err != nil {
		return err
	}
	if err := q.SetMemberType(ctx, membersql.SetMemberTypeParams{ID: id, MemberType: typ}); err != nil {
		return err
	}
	if typ == "requester" {
		// Si tolgono tutti i ruoli diretti: un richiedente usa solo il portale.
		if err := q.DeleteDirectRoles(ctx, id); err != nil {
			return err
		}
		if err := q.InsertDirectRoleByKey(ctx, membersql.InsertDirectRoleByKeyParams{ID: db.NewID(), MemberID: id, Key: "requester"}); err != nil {
			return err
		}
	} else if err := q.DeleteDirectRolesByKey(ctx, membersql.DeleteDirectRolesByKeyParams{MemberID: id, Key: "requester"}); err != nil {
		return err
	}
	return ensureAdmin(ctx, tx)
}
