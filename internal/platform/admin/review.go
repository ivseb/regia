package admin

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/membersql"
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

// unassignedPayload è il registro della revoca di un incarico di ruolo.
type unassignedPayload struct {
	Assignment string  `json:"assignment"`
	Member     *string `json:"member"`
	Group      *string `json:"group"`
}

// RevokeAssignment toglie un'assegnazione di ruolo (a una persona o a un gruppo). La provenienza (via) la
// decide il chiamante: le sue chiavi si aggiungono al registro così come arrivano.
func RevokeAssignment(ctx context.Context, tx pgx.Tx, a Actor, assignmentID string, via map[string]any) error {
	if !ValidID(assignmentID) {
		return ErrGone
	}
	return savepoint(ctx, tx, func(tx pgx.Tx) error { return a.unassign(ctx, tx, assignmentID, via) })
}

func (a Actor) unassign(ctx context.Context, tx pgx.Tx, assignmentID string, via map[string]any) error {
	q := membersql.New(tx)
	ra, err := q.AssignmentToRevoke(ctx, assignmentID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrGone
		}
		return err
	}
	// Non si toglie un ruolo che non si potrebbe dare (permessi letti prima di toglierlo).
	if err := a.canGrant(ctx, tx, ra.Permissions); err != nil {
		return err
	}
	if err := q.DeleteRoleAssignment(ctx, assignmentID); err != nil {
		return err
	}
	if err := ensureAdmin(ctx, tx); err != nil {
		return err
	}
	return a.auditVia(ctx, tx, "role.unassign", "role", ra.RoleID,
		unassignedPayload{Assignment: assignmentID, Member: ra.MemberID, Group: ra.GroupID}, via)
}

// auditVia scrive l'evento con in più le chiavi di provenienza date dal chiamante.
func (a Actor) auditVia(ctx context.Context, tx pgx.Tx, action, entityType, entityID string, payload any, via map[string]any) error {
	if len(via) == 0 {
		return a.audit(ctx, tx, action, entityType, entityID, payload)
	}
	merged, err := withExtra(payload, via)
	if err != nil {
		return err
	}
	return a.audit(ctx, tx, action, entityType, entityID, merged)
}

// GroupIdPManaged dice se il gruppo è governato dall'IdP (destinazione di una mappatura).
func GroupIdPManaged(ctx context.Context, tx pgx.Tx, groupID string) (bool, error) {
	return membersql.New(tx).GroupIdPManaged(ctx, groupID)
}

// RemoveFromGroup toglie una persona da un gruppo gestito a mano. Un gruppo governato dall'IdP
// risponde ErrIdPManaged: la revoca va fatta nell'IdP.
func RemoveFromGroup(ctx context.Context, tx pgx.Tx, a Actor, groupID, memberID string, via map[string]any) error {
	if !ValidID(groupID) || !ValidID(memberID) {
		return ErrGone
	}
	return savepoint(ctx, tx, func(tx pgx.Tx) error {
		q := membersql.New(tx)
		system, err := q.GroupIsSystem(ctx, groupID)
		if err != nil {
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
		removed, err := q.DeleteGroupMember(ctx, membersql.DeleteGroupMemberParams{GroupID: groupID, MemberID: memberID})
		if err != nil {
			return err
		}
		if removed == 0 {
			return ErrGone
		}
		if err := ensureAdmin(ctx, tx); err != nil {
			return err
		}
		return a.auditVia(ctx, tx, "group.member_remove", "group", groupID, groupMemberPayload{Member: memberID}, via)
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
		m, err := membersql.New(tx).MemberAccountForUpdate(ctx, memberID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrGone
			}
			return err
		}
		if m.Status != "active" && m.Status != "invited" {
			return ErrGone
		}
		if err := a.canActOn(ctx, tx, memberID); err != nil {
			return err
		}
		payload, err := suspendMember(ctx, tx, memberID, m.AccountID, "admin")
		if err != nil {
			return err
		}
		payload.From = m.Status
		return a.auditVia(ctx, tx, "member.suspend", "member", memberID, payload, via)
	})
}
