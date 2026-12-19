package admin

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/db"
	"regia/internal/platform/separation"
	"regia/internal/platform/sqlval"
)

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
		var exists bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from role_assignments where role_id = $1 and space_id is null and element_id is null and unit_id is null and discovery_id is null and config_kind is null
			and member_id is not distinct from $2::uuid and group_id is not distinct from $3::uuid)`,
			roleID, sqlval.NullableTrim(memberID), sqlval.NullableTrim(groupID)).Scan(&exists); err != nil {
			return err
		}
		if exists {
			return conflict("role.already_assigned", "il ruolo è già assegnato")
		}
		if err := checkAssignable(ctx, tx, a, roleID, memberID, until); err != nil {
			return err
		}
		payload := map[string]any{"assignment": id, "member": sqlval.NullableTrim(memberID), "group": sqlval.NullableTrim(groupID), "expires_at": until}
		var err error
		if warnings, err = checkSeparation(ctx, tx, roleID, memberID, groupID, override, payload); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "insert into role_assignments (tenant_id, id, role_id, member_id, group_id, expires_at) values (app_tenant(), $1, $2, $3, $4, $5)",
			id, roleID, sqlval.NullableTrim(memberID), sqlval.NullableTrim(groupID), until); err != nil {
			if isFK(err) {
				return invalid("role_id", "ruolo, membro o gruppo inesistente")
			}
			return err
		}
		return a.audit(ctx, tx, "role.assign", "role", roleID, payload)
	})
	return id, warnings, err
}

// checkAssignable: chi assegna può dare quei permessi, la scadenza rispetta il ruolo e la persona può riceverlo.
func checkAssignable(ctx context.Context, tx pgx.Tx, a Actor, roleID, memberID string, until *time.Time) error {
	var perms []string
	var externalOrg bool
	var maxDays *int
	if err := tx.QueryRow(ctx, "select permissions, external_org, expiry_max_days from roles where id = $1", roleID).Scan(&perms, &externalOrg, &maxDays); err != nil {
		return invalid("role_id", "ruolo inesistente")
	}
	if err := a.canGrant(ctx, tx, perms); err != nil {
		return err
	}
	if err := roleExpiryRule(maxDays, until); err != nil {
		return err
	}
	if memberID == "" {
		return nil
	}
	var status, typ string
	if err := tx.QueryRow(ctx, "select status, member_type from members where id = $1", memberID).Scan(&status, &typ); err != nil || status == "anonymized" {
		return invalid("member_id", "membro inesistente")
	}
	if typ == "supplier" && !externalOrg {
		return supplierNoRoles()
	}
	return nil
}
