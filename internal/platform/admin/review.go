package admin

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// Revoche dentro una transazione già aperta, per la revisione degli accessi
// (internal/modules/access). Valgono le stesse regole delle azioni da interfaccia: nessuno toglie
// un ruolo o un gruppo che non potrebbe dare (escalation.go), l'appartenenza ai gruppi governati
// dall'IdP non si cambia in Regia, l'ultimo amministratore resta. L'audit è quello di sempre, con
// in più la provenienza (via).
//
// Ogni funzione lavora in un punto di salvataggio: se la revoca non si può fare, la transazione
// del chiamante prosegue e l'errore (*Error) dice perché.

// ErrGone: quello che si voleva togliere non c'è più.
var ErrGone = &Error{Status: 409, Code: "access.gone", Msg: "l'accesso non c'è più"}

func savepoint(ctx context.Context, tx pgx.Tx, fn func(pgx.Tx) error) error {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	if err := fn(sp); err != nil {
		_ = sp.Rollback(ctx)
		return err
	}
	return sp.Commit(ctx)
}

// RevokeAssignment toglie un'assegnazione di ruolo (a una persona o a un gruppo).
func RevokeAssignment(ctx context.Context, tx pgx.Tx, a Actor, assignmentID string, via map[string]any) error {
	if !ValidID(assignmentID) {
		return ErrGone
	}
	return savepoint(ctx, tx, func(tx pgx.Tx) error { return a.unassign(ctx, tx, assignmentID, via) })
}

func (a Actor) unassign(ctx context.Context, tx pgx.Tx, assignmentID string, via map[string]any) error {
	var roleID string
	var memberID, groupID *string
	var perms []string
	if err := tx.QueryRow(ctx, `select ra.role_id, ra.member_id, ra.group_id, r.permissions from role_assignments ra
		join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id where ra.id = $1 and ra.element_id is null and ra.discovery_id is null and ra.config_kind is null for update of ra`, assignmentID).
		Scan(&roleID, &memberID, &groupID, &perms); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrGone
		}
		return err
	}
	// Non si toglie un ruolo che non si potrebbe dare (permessi letti prima di toglierlo).
	if err := a.canGrant(ctx, tx, perms); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "delete from role_assignments where id = $1", assignmentID); err != nil {
		return err
	}
	if err := ensureAdmin(ctx, tx); err != nil {
		return err
	}
	payload := map[string]any{"assignment": assignmentID, "member": memberID, "group": groupID}
	for k, v := range via {
		payload[k] = v
	}
	return a.audit(ctx, tx, "role.unassign", "role", roleID, payload)
}

// GroupIdPManaged dice se il gruppo è governato dall'IdP (destinazione di una mappatura).
func GroupIdPManaged(ctx context.Context, tx pgx.Tx, groupID string) (bool, error) {
	var managed bool
	err := tx.QueryRow(ctx, "select exists (select 1 from idp_group_mappings where group_id = $1)", groupID).Scan(&managed)
	return managed, err
}

// RemoveFromGroup toglie una persona da un gruppo gestito a mano. Un gruppo governato dall'IdP
// risponde ErrIdPManaged: la revoca va fatta nell'IdP.
func RemoveFromGroup(ctx context.Context, tx pgx.Tx, a Actor, groupID, memberID string, via map[string]any) error {
	if !ValidID(groupID) || !ValidID(memberID) {
		return ErrGone
	}
	return savepoint(ctx, tx, func(tx pgx.Tx) error {
		var system bool
		if err := tx.QueryRow(ctx, "select system_kind is not null from groups where id = $1", groupID).Scan(&system); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrGone
			}
			return err
		}
		if system {
			return conflict("group.system", "da «Tutti i membri» non si toglie nessuno: si sospende il membro")
		}
		if err := checkNotIdPManaged(ctx, tx, []string{groupID}); err != nil {
			return err
		}
		if err := a.canGrantGroups(ctx, tx, []string{groupID}); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, "delete from group_members where group_id = $1 and member_id = $2", groupID, memberID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrGone
		}
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
		payload := map[string]any{"member": memberID}
		for k, v := range via {
			payload[k] = v
		}
		return a.audit(ctx, tx, "group.member_remove", "group", groupID, payload)
	})
}

// SuspendForReview sospende un membro (sospensione unica, fonte admin): è la revoca
// dell'accesso di un esterno. Chi decide deve avere almeno i permessi del membro.
func SuspendForReview(ctx context.Context, tx pgx.Tx, a Actor, memberID string, via map[string]any) error {
	if !ValidID(memberID) {
		return ErrGone
	}
	if memberID == a.MemberID {
		return ErrSelf
	}
	return savepoint(ctx, tx, func(tx pgx.Tx) error {
		var accountID *string
		var status string
		if err := tx.QueryRow(ctx, "select account_id, status from members where id = $1 for update", memberID).Scan(&accountID, &status); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrGone
			}
			return err
		}
		if status != "active" && status != "invited" {
			return ErrGone
		}
		if err := a.canActOn(ctx, tx, memberID); err != nil {
			return err
		}
		payload, err := suspendMember(ctx, tx, memberID, accountID, "admin")
		if err != nil {
			return err
		}
		payload["from"] = status
		for k, v := range via {
			payload[k] = v
		}
		return a.audit(ctx, tx, "member.suspend", "member", memberID, payload)
	})
}
