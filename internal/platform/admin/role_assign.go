package admin

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
	"regia/internal/platform/db"
	"regia/internal/platform/i18n"
	"regia/internal/platform/separation"
)

// codeAlreadyAssigned: chi importa i gruppi lo tratta come «già fatto».
const codeAlreadyAssigned = "role.already_assigned"

// roleExpiryRule: un ruolo con scadenza obbligatoria (expiry_max_days) si assegna solo con una scadenza entro
// quel limite, a chiunque. Vale anche quando la scadenza si cambia dopo.
func roleExpiryRule(maxDays *int, at *time.Time) error {
	if maxDays == nil {
		return nil
	}
	if at == nil {
		return &Error{Status: 422, Code: "validation.role.expiry_required", Field: "expires_at",
			Msg: "questo ruolo si assegna solo con una scadenza"}
	}
	if at.After(time.Now().Add(time.Duration(*maxDays) * 24 * time.Hour)) {
		return &Error{Status: 422, Code: "validation.role.expiry_too_long", Field: "expires_at",
			Msg: "la scadenza di questo ruolo non può superare il limite del ruolo"}
	}
	return nil
}

// roleAssignedPayload è il registro di un incarico di ruolo d'organizzazione; i campi della separazione dei
// compiti si aggiungono solo quando ci sono conflitti.
type roleAssignedPayload struct {
	Assignment         string               `json:"assignment"`
	Member             *string              `json:"member"`
	Group              *string              `json:"group"`
	ExpiresAt          *time.Time           `json:"expires_at"`
	SeparationOverride string               `json:"separation_override,omitempty"`
	SeparationWarnings []separation.Warning `json:"separation_warnings,omitempty"`
}

// AssignUntil assegna un ruolo (a livello di tenant) a un membro o a un gruppo, con una scadenza se serve. Una
// persona esterna (di un fornitore) riceve solo i ruoli segnati «assegnabile a un esterno»: sono l'unica
// eccezione al tetto degli esterni, e hanno sempre la scadenza. Se il ruolo è incompatibile con un altro che la
// persona ha già (separazione dei compiti) l'incarico si crea con un avviso, oppure, se l'organizzazione lo
// chiede, solo con la motivazione d'ufficio in override.
func (s *Service) AssignUntil(ctx context.Context, a Actor, roleID, memberID, groupID string, until *time.Time, override string) (string, []separation.Warning, error) {
	if !ValidID(roleID) {
		return "", nil, ErrNotFound
	}
	if (memberID == "") == (groupID == "") {
		return "", nil, invalid("member_id", "indica un membro oppure un gruppo")
	}
	if (memberID != "" && !ValidID(memberID)) || (groupID != "" && !ValidID(groupID)) {
		return "", nil, invalid("member_id", "membro o gruppo inesistente")
	}
	if until != nil {
		if err := checkExpiry("expires_at", *until); err != nil {
			return "", nil, err
		}
	}
	id := db.NewID()
	warnings := []separation.Warning{}
	err := s.tx(ctx, a, func(tx pgx.Tx) error {
		var err error
		warnings, err = assignRole(ctx, tx, a, id, roleID, memberID, groupID, until, override)
		return err
	})
	return id, warnings, err
}

// assignRole crea l'incarico id dentro la transazione di chi chiama.
func assignRole(ctx context.Context, tx pgx.Tx, a Actor, id, roleID, memberID, groupID string, until *time.Time, override string) ([]separation.Warning, error) {
	q := membersql.New(tx)
	holderMember, holderGroup := optionalTrim(memberID), optionalTrim(groupID)
	exists, err := q.RoleAssignmentExists(ctx, membersql.RoleAssignmentExistsParams{RoleID: roleID, MemberID: holderMember, GroupID: holderGroup})
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, conflict(codeAlreadyAssigned, "il ruolo è già assegnato")
	}
	if err := checkAssignable(ctx, tx, a, roleID, memberID, groupID, until); err != nil {
		return nil, err
	}
	payload := roleAssignedPayload{Assignment: id, Member: holderMember, Group: holderGroup, ExpiresAt: until}
	warnings, err := checkSeparation(ctx, tx, roleID, memberID, groupID, override, &payload)
	if err != nil {
		return warnings, err
	}
	if err := q.InsertRoleAssignment(ctx, membersql.InsertRoleAssignmentParams{ID: id, RoleID: roleID, MemberID: holderMember, GroupID: holderGroup, ExpiresAt: until}); err != nil {
		if isFK(err) {
			return warnings, invalid("role_id", "ruolo, membro o gruppo inesistente")
		}
		return warnings, err
	}
	return warnings, a.audit(ctx, tx, "role.assign", "role", roleID, payload)
}

// checkAssignable: chi assegna può dare quei permessi, la scadenza rispetta il ruolo e la persona può riceverlo.
func checkAssignable(ctx context.Context, tx pgx.Tx, a Actor, roleID, memberID, groupID string, until *time.Time) error {
	q := membersql.New(tx)
	role, err := q.RoleForAssignment(ctx, roleID)
	if err != nil {
		return invalid("role_id", "ruolo inesistente")
	}
	if !role.OrgScope {
		return organizationRoleRequired("role_id")
	}
	if err := a.canGrant(ctx, tx, role.Permissions); err != nil {
		return err
	}
	if err := roleExpiryRule(optionalDays(role.ExpiryMaxDays), until); err != nil {
		return err
	}
	if memberID == "" {
		return checkUnitGroupRole(ctx, tx, groupID, role.Permissions)
	}
	m, err := q.MemberKind(ctx, memberID)
	if err != nil || m.Status == "anonymized" {
		return invalid("member_id", "membro inesistente")
	}
	if m.MemberType == "supplier" && !role.ExternalOrg {
		return supplierNoRoles()
	}
	return nil
}

// organizationRoleRequired: il ruolo vale solo su un'unità o su un oggetto, non su tutta l'organizzazione.
func organizationRoleRequired(field string) error {
	const code = "validation.role.organization_scope"
	return &Error{Status: 422, Code: code, Field: field, Msg: i18n.T(i18n.Default, code)}
}
