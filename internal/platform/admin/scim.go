package admin

// SCIM 2.0 (RFC 7643/7644): le operazioni su utenti e gruppi, già tradotte dal protocollo
// (internal/api/scim/scim.go). Chi agisce è il token SCIM dell'organizzazione.
//
//   - Utente = membro. La creazione riusa l'account con la stessa email e non dà ruoli.
//   - active=false e DELETE sospendono (suspended_source = idp): niente cancellazioni,
//     l'audit resta. active=true riattiva solo chi aveva sospeso l'IdP.
//   - Gruppo = gruppo dell'IdP (idp_groups). Conta solo se è mappato su un gruppo di Regia;
//     SCIM non crea gruppi di Regia e non assegna ruoli.

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/idpsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// SCIMActor è il token SCIM che agisce.
type SCIMActor struct {
	TenantID string
	TokenID  string
}

func (a SCIMActor) audit(ctx context.Context, tx pgx.Tx, action, entityType, entityID string, payload any) error {
	// Il token SCIM si aggiunge ai dati di ogni evento: la mappa nasce dall'unione con quelli dell'azione.
	merged, err := withExtra(payload, map[string]any{"scim_token": a.TokenID})
	if err != nil {
		return err
	}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: entityID}, merged)
}

// SCIMError è un errore del protocollo SCIM (status HTTP e scimType).
type SCIMError struct {
	Status   int
	SCIMType string
	Detail   string
}

// Error restituisce il dettaglio dell'errore SCIM; stato e tipo servono alla risposta nel formato del protocollo.
func (e *SCIMError) Error() string { return e.Detail }

var (
	// ErrSCIMNotFound: la risorsa SCIM richiesta non esiste nell'organizzazione (404).
	ErrSCIMNotFound = &SCIMError{Status: 404, Detail: "risorsa inesistente"}
)

func scimInvalid(detail string) error {
	return &SCIMError{Status: 400, SCIMType: "invalidValue", Detail: detail}
}

// SCIMUser è un utente SCIM.
type SCIMUser struct {
	ID          string
	ExternalID  string
	UserName    string
	DisplayName string
	Email       string
	Active      bool
	// Department: il reparto dall'estensione enterprise (department, altrimenti costCenter).
	Department string
	Created    time.Time
	Modified   time.Time
}

// SCIMRef è un membro di un gruppo.
type SCIMRef struct {
	Value   string
	Display string
}

// SCIMGroup è un gruppo SCIM.
type SCIMGroup struct {
	ID          string
	ExternalID  string
	DisplayName string
	Members     []SCIMRef
	Created     time.Time
	Modified    time.Time
}

// SCIMFilter è un filtro «attributo eq valore» (gli unici che usano Entra ID, Okta e Kanidm).
type SCIMFilter struct {
	Attr  string // minuscolo: username, externalid, id, emails.value, displayname
	Value string
}

func (s *Service) scimTx(ctx context.Context, a SCIMActor, fn func(pgx.Tx) error) error {
	return s.db.InTenant(ctx, a.TenantID, db.TenantOpts{}, fn)
}

// userFilter converte il filtro SCIM nei parametri facoltativi delle query: ne vale al più uno.
func userFilter(f *SCIMFilter) (username, externalID, id, email *string, err error) {
	if f == nil {
		return nil, nil, nil, nil, nil
	}
	v := f.Value
	switch f.Attr {
	case "username":
		username = &v
	case "externalid":
		externalID = &v
	case "id":
		id = &v
	case "emails.value", "emails":
		email = &v
	default:
		err = &SCIMError{Status: 400, SCIMType: "invalidFilter", Detail: "filtro non supportato: " + f.Attr}
	}
	return username, externalID, id, email, err
}

// SCIMListUsers elenca gli utenti (startIndex da 1).
func (s *Service) SCIMListUsers(ctx context.Context, a SCIMActor, f *SCIMFilter, start, count int) ([]SCIMUser, int, error) {
	username, externalID, id, email, err := userFilter(f)
	if err != nil {
		return nil, 0, err
	}
	if id != nil && !ValidID(*id) {
		return []SCIMUser{}, 0, nil
	}
	out := []SCIMUser{}
	var total int
	err = s.scimTx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		n, err := q.CountSCIMUsers(ctx, idpsql.CountSCIMUsersParams{Username: username, ExternalID: externalID, ID: id, Email: email})
		if err != nil {
			return err
		}
		total = int(n)
		rows, err := q.ListSCIMUsers(ctx, idpsql.ListSCIMUsersParams{Username: username, ExternalID: externalID, ID: id, Email: email,
			RowOffset: int64(start - 1), RowLimit: int64(count)})
		if err != nil {
			return err
		}
		for _, r := range rows {
			out = append(out, SCIMUser(r))
		}
		return nil
	})
	return out, total, err
}

// SCIMGetUser legge un utente.
func (s *Service) SCIMGetUser(ctx context.Context, a SCIMActor, id string) (*SCIMUser, error) {
	if !ValidID(id) {
		return nil, ErrSCIMNotFound
	}
	var u SCIMUser
	err := s.scimTx(ctx, a, func(tx pgx.Tx) error {
		r, err := idpsql.New(tx).GetSCIMUser(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrSCIMNotFound
		}
		u = SCIMUser(r)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func cleanSCIMUser(u *SCIMUser) error {
	u.UserName = strings.TrimSpace(u.UserName)
	u.ExternalID = strings.TrimSpace(u.ExternalID)
	if u.UserName == "" || len(u.UserName) > 254 {
		return scimInvalid("userName obbligatorio")
	}
	if len(u.ExternalID) > 300 {
		return scimInvalid("externalId troppo lungo")
	}
	email := strings.TrimSpace(u.Email)
	if email == "" && strings.Contains(u.UserName, "@") {
		email = u.UserName
	}
	addr, err := mail.ParseAddress(email)
	if err != nil || addr.Address != email || len(email) > 254 {
		return scimInvalid("serve un'email valida (emails o userName)")
	}
	u.Email = strings.ToLower(email)
	u.Department = cleanName(u.Department, 200)
	u.DisplayName = cleanName(u.DisplayName, 120)
	if u.DisplayName == "" {
		u.DisplayName = u.Email[:strings.IndexByte(u.Email, '@')]
	}
	return nil
}

// scimUserCreatedPayload è il registro della creazione di un utente SCIM.
type scimUserCreatedPayload struct {
	Account    string `json:"account"`
	NewAccount bool   `json:"new_account"`
	Active     bool   `json:"active"`
}

func scimUserExists() error {
	return &SCIMError{Status: 409, SCIMType: "uniqueness", Detail: "l'utente esiste già"}
}

// SCIMCreateUser crea un utente: account riusato se esiste, membro senza ruoli.
func (s *Service) SCIMCreateUser(ctx context.Context, a SCIMActor, u SCIMUser) (*SCIMUser, error) {
	if err := cleanSCIMUser(&u); err != nil {
		return nil, err
	}
	memberID := db.NewID()
	err := s.scimTx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		taken, err := q.SCIMUserTaken(ctx, idpsql.SCIMUserTakenParams{UserName: u.UserName, Email: u.Email})
		if err != nil {
			return err
		}
		if taken {
			return scimUserExists()
		}
		accountID, err := q.AccountIDByEmail(ctx, u.Email)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		newAccount := accountID == ""
		if newAccount {
			accountID = db.NewID()
			if err := q.InsertAccount(ctx, idpsql.InsertAccountParams{ID: accountID, Email: u.Email, DisplayName: u.DisplayName}); err != nil {
				if isUnique(err) {
					return scimUserExists()
				}
				return err
			}
		}
		status, src := "active", (*string)(nil)
		if !u.Active {
			suspended := "idp"
			status, src = "suspended", &suspended
		}
		if err := q.InsertSCIMMember(ctx, idpsql.InsertSCIMMemberParams{ID: memberID, AccountID: accountID, DisplayName: u.DisplayName, Email: u.Email,
			Status: status, ExternalID: u.ExternalID, UserName: u.UserName, SuspendedSource: src, Department: u.Department}); err != nil {
			if isUnique(err) {
				return scimUserExists()
			}
			return err
		}
		if err := q.AddToAllMembersGroup(ctx, memberID); err != nil {
			return err
		}
		if err := syncMembers(ctx, tx, []string{memberID}); err != nil {
			return err
		}
		return a.audit(ctx, tx, "scim.user.create", "member", memberID, scimUserCreatedPayload{Account: accountID, NewAccount: newAccount, Active: u.Active})
	})
	if err != nil {
		return nil, err
	}
	return s.SCIMGetUser(ctx, a, memberID)
}

// SCIMReplaceUser sostituisce gli attributi dell'utente (PUT, e PATCH dopo aver applicato
// le operazioni). L'email dell'account non cambia: è globale e vale anche altrove.
func (s *Service) SCIMReplaceUser(ctx context.Context, a SCIMActor, id string, u SCIMUser) (*SCIMUser, error) {
	if !ValidID(id) {
		return nil, ErrSCIMNotFound
	}
	if err := cleanSCIMUser(&u); err != nil {
		return nil, err
	}
	err := s.scimTx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		cur, err := q.SCIMMemberForUpdate(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrSCIMNotFound
			}
			return err
		}
		if err := q.UpdateSCIMMember(ctx, idpsql.UpdateSCIMMemberParams{ID: id, DisplayName: u.DisplayName, UserName: u.UserName,
			ExternalID: u.ExternalID, Email: u.Email, Department: u.Department}); err != nil {
			if isUnique(err) {
				return &SCIMError{Status: 409, SCIMType: "uniqueness", Detail: "userName già usato da un altro utente"}
			}
			return err
		}
		active := cur.Status == "active" || cur.Status == "invited"
		done := func(err error) error {
			if err != nil {
				return err
			}
			return syncMembers(ctx, tx, []string{id})
		}
		switch {
		case active && !u.Active:
			payload, err := suspendMember(ctx, tx, id, cur.AccountID, "idp")
			if errors.Is(err, ErrLastAdmin) {
				return &SCIMError{Status: 409, Detail: "l'utente è l'ultimo amministratore attivo dell'organizzazione: non si sospende"}
			}
			if err != nil {
				return err
			}
			payload.From = cur.Status
			return done(a.audit(ctx, tx, "scim.user.suspend", "member", id, payload))
		case !active && u.Active && cur.SuspendedSource != nil && *cur.SuspendedSource == "idp":
			if err := q.ReactivateMember(ctx, id); err != nil {
				return err
			}
			return done(a.audit(ctx, tx, "scim.user.reactivate", "member", id, nil))
		}
		return done(a.audit(ctx, tx, "scim.user.update", "member", id, nil))
	})
	if err != nil {
		return nil, err
	}
	return s.SCIMGetUser(ctx, a, id)
}

// SCIMDeleteUser sospende l'utente (non lo cancella).
func (s *Service) SCIMDeleteUser(ctx context.Context, a SCIMActor, id string) error {
	u, err := s.SCIMGetUser(ctx, a, id)
	if err != nil {
		return err
	}
	u.Active = false
	_, err = s.SCIMReplaceUser(ctx, a, id, *u)
	return err
}

// ---------------------------------------------------------------------
// Gruppi
// ---------------------------------------------------------------------

func (s *Service) loadGroup(ctx context.Context, tx pgx.Tx, id string, members bool) (*SCIMGroup, error) {
	q := idpsql.New(tx)
	r, err := q.GetSCIMGroup(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrSCIMNotFound
		}
		return nil, err
	}
	g := SCIMGroup{ID: r.ID, ExternalID: r.ExternalID, DisplayName: r.DisplayName, Created: r.CreatedAt, Modified: r.UpdatedAt, Members: []SCIMRef{}}
	if members {
		refs, err := q.SCIMGroupMembers(ctx, id)
		if err != nil {
			return nil, err
		}
		for _, m := range refs {
			g.Members = append(g.Members, SCIMRef(m))
		}
	}
	return &g, nil
}

// groupFilter converte il filtro SCIM sui gruppi nei parametri facoltativi delle query: ne vale al più uno.
func groupFilter(f *SCIMFilter) (displayName, externalID, id *string, err error) {
	if f == nil {
		return nil, nil, nil, nil
	}
	v := f.Value
	switch f.Attr {
	case "displayname":
		displayName = &v
	case "externalid":
		externalID = &v
	case "id":
		id = &v
	default:
		err = &SCIMError{Status: 400, SCIMType: "invalidFilter", Detail: "filtro non supportato: " + f.Attr}
	}
	return displayName, externalID, id, err
}

// SCIMListGroups elenca i gruppi arrivati da SCIM.
func (s *Service) SCIMListGroups(ctx context.Context, a SCIMActor, f *SCIMFilter, start, count int, members bool) ([]SCIMGroup, int, error) {
	displayName, externalID, id, err := groupFilter(f)
	if err != nil {
		return nil, 0, err
	}
	if id != nil && !ValidID(*id) {
		return []SCIMGroup{}, 0, nil
	}
	out := []SCIMGroup{}
	var total int
	err = s.scimTx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		n, err := q.CountSCIMGroups(ctx, idpsql.CountSCIMGroupsParams{DisplayName: displayName, ExternalID: externalID, ID: id})
		if err != nil {
			return err
		}
		total = int(n)
		ids, err := q.ListSCIMGroupIDs(ctx, idpsql.ListSCIMGroupIDsParams{DisplayName: displayName, ExternalID: externalID, ID: id,
			RowOffset: int64(start - 1), RowLimit: int64(count)})
		if err != nil {
			return err
		}
		for _, id := range ids {
			g, err := s.loadGroup(ctx, tx, id, members)
			if err != nil {
				return err
			}
			out = append(out, *g)
		}
		return nil
	})
	return out, total, err
}

// SCIMGetGroup legge un gruppo.
func (s *Service) SCIMGetGroup(ctx context.Context, a SCIMActor, id string, members bool) (*SCIMGroup, error) {
	if !ValidID(id) {
		return nil, ErrSCIMNotFound
	}
	var g *SCIMGroup
	err := s.scimTx(ctx, a, func(tx pgx.Tx) error {
		var err error
		g, err = s.loadGroup(ctx, tx, id, members)
		return err
	})
	return g, err
}

// setGroupMembers porta l'appartenenza al gruppo dell'IdP all'elenco dato e riallinea i
// gruppi governati di chi entra o esce.
func setGroupMembers(ctx context.Context, tx pgx.Tx, groupID string, memberIDs []string) (added, removed int, err error) {
	for _, m := range memberIDs {
		if !ValidID(m) {
			return 0, 0, scimInvalid("membro inesistente: " + m)
		}
	}
	q := idpsql.New(tx)
	known, err := q.CountKnownMembers(ctx, memberIDs)
	if err != nil {
		return 0, 0, err
	}
	if int(known) != len(uniq(memberIDs)) {
		return 0, 0, scimInvalid("uno o più membri inesistenti")
	}
	out, err := q.DeleteGroupMembersNotIn(ctx, idpsql.DeleteGroupMembersNotInParams{IdpGroupID: groupID, MemberIds: memberIDs})
	if err != nil {
		return 0, 0, err
	}
	in, err := q.InsertGroupMembers(ctx, idpsql.InsertGroupMembersParams{IdpGroupID: groupID, MemberIds: uniq(memberIDs)})
	if err != nil {
		return 0, 0, err
	}
	if err := reconcile(ctx, tx, append(out, in...)); err != nil {
		return 0, 0, err
	}
	return len(in), len(out), nil
}

func uniq(v []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range v {
		s = strings.ToLower(s)
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func lastAdminSCIM(err error) error {
	if errors.Is(err, ErrLastAdmin) {
		return &SCIMError{Status: 409, Detail: "la modifica lascerebbe l'organizzazione senza amministratori attivi"}
	}
	return err
}

// scimGroupPayload è il registro della creazione o della modifica di un gruppo SCIM.
type scimGroupPayload struct {
	MembersAdded   int `json:"members_added"`
	MembersRemoved int `json:"members_removed"`
}

// scimGroupDeletedPayload è il registro della cancellazione di un gruppo SCIM.
type scimGroupDeletedPayload struct {
	Members int `json:"members"`
}

func memberRefs(g SCIMGroup) []string {
	refs := make([]string, 0, len(g.Members))
	for _, m := range g.Members {
		refs = append(refs, m.Value)
	}
	return refs
}

// SCIMCreateGroup crea un gruppo dell'IdP. Se lo stesso identificativo era stato scritto a
// mano o visto nel claim (per mapparlo in anticipo), il gruppo si adotta.
func (s *Service) SCIMCreateGroup(ctx context.Context, a SCIMActor, g SCIMGroup) (*SCIMGroup, error) {
	g.DisplayName = cleanName(g.DisplayName, 200)
	g.ExternalID = strings.TrimSpace(g.ExternalID)
	if g.DisplayName == "" {
		return nil, scimInvalid("displayName obbligatorio")
	}
	key := g.ExternalID
	if key == "" {
		key = g.DisplayName
	}
	if len(key) > 300 {
		return nil, scimInvalid("externalId troppo lungo")
	}
	var id string
	err := s.scimTx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		existing, err := q.IdPGroupByExternalID(ctx, key)
		switch {
		case err == nil && existing.Source == "scim":
			return &SCIMError{Status: 409, SCIMType: "uniqueness", Detail: "il gruppo esiste già"}
		case err == nil:
			id = existing.ID
			if err := q.AdoptIdPGroup(ctx, idpsql.AdoptIdPGroupParams{ID: id, DisplayName: g.DisplayName}); err != nil {
				return err
			}
		case errors.Is(err, pgx.ErrNoRows):
			id = db.NewID()
			if err := q.InsertSCIMGroup(ctx, idpsql.InsertSCIMGroupParams{ID: id, ExternalID: key, DisplayName: g.DisplayName}); err != nil {
				return err
			}
		default:
			return err
		}
		in, out, err := setGroupMembers(ctx, tx, id, memberRefs(g))
		if err != nil {
			return lastAdminSCIM(err)
		}
		return a.audit(ctx, tx, "scim.group.create", "idp_group", id, scimGroupPayload{MembersAdded: in, MembersRemoved: out})
	})
	if err != nil {
		return nil, err
	}
	return s.SCIMGetGroup(ctx, a, id, true)
}

// SCIMReplaceGroup sostituisce nome e membri (PUT, e PATCH dopo aver applicato le
// operazioni). L'identificativo esterno resta: le mappature lo usano.
func (s *Service) SCIMReplaceGroup(ctx context.Context, a SCIMActor, id string, g SCIMGroup) (*SCIMGroup, error) {
	if !ValidID(id) {
		return nil, ErrSCIMNotFound
	}
	g.DisplayName = cleanName(g.DisplayName, 200)
	if g.DisplayName == "" {
		return nil, scimInvalid("displayName obbligatorio")
	}
	err := s.scimTx(ctx, a, func(tx pgx.Tx) error {
		n, err := idpsql.New(tx).RenameSCIMGroup(ctx, idpsql.RenameSCIMGroupParams{ID: id, DisplayName: g.DisplayName})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrSCIMNotFound
		}
		in, out, err := setGroupMembers(ctx, tx, id, memberRefs(g))
		if err != nil {
			return lastAdminSCIM(err)
		}
		return a.audit(ctx, tx, "scim.group.update", "idp_group", id, scimGroupPayload{MembersAdded: in, MembersRemoved: out})
	})
	if err != nil {
		return nil, err
	}
	return s.SCIMGetGroup(ctx, a, id, true)
}

// SCIMDeleteGroup cancella il gruppo dell'IdP (e le sue mappature) e riallinea i membri.
func (s *Service) SCIMDeleteGroup(ctx context.Context, a SCIMActor, id string) error {
	if !ValidID(id) {
		return ErrSCIMNotFound
	}
	return s.scimTx(ctx, a, func(tx pgx.Tx) error {
		q := idpsql.New(tx)
		members, err := q.IdPGroupMemberIDs(ctx, id)
		if err != nil {
			return err
		}
		n, err := q.DeleteSCIMGroup(ctx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrSCIMNotFound
		}
		if err := reconcile(ctx, tx, members); err != nil {
			return lastAdminSCIM(err)
		}
		return a.audit(ctx, tx, "scim.group.delete", "idp_group", id, scimGroupDeletedPayload{Members: len(members)})
	})
}
