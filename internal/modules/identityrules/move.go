package identityrules

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/identityrules/internal/identityrulessql"
)

// confirmDays: i giorni che hanno i responsabili per confermare un incarico manuale legato alla
// vecchia unità di chi si è spostato.
const confirmDays = 30

// markMoved dà una scadenza di conferma agli incarichi manuali della persona che valgono nel
// sottoalbero della vecchia unità e non in quello della nuova, e avvisa i due responsabili.
// Gli incarichi da regola non servono: seguono la persona da soli.
func markMoved(ctx context.Context, tx pgx.Tx, memberID, from, to string) error {
	q := identityrulessql.New(tx)
	ids, err := q.MarkMovedAssignments(ctx, identityrulessql.MarkMovedAssignmentsParams{
		MemberID: memberID, FromUnit: from, ToUnit: to, ConfirmDays: confirmDays})
	if err != nil || len(ids) == 0 {
		return err
	}
	for _, id := range ids {
		if err := record(ctx, tx, engine.Actor{}, "assignment.confirm_pending", "role_assignment", id,
			&moveAudit{MemberID: memberID, From: from, To: to}); err != nil {
			return err
		}
	}
	n, err := q.MovedNotice(ctx, identityrulessql.MovedNoticeParams{MemberID: memberID, FromUnit: from, ToUnit: to, ConfirmDays: confirmDays})
	if err != nil {
		return err
	}
	_, err = notify.EmitDirectPayload(ctx, tx, notify.KindAccess, n.Managers, confirmNotice{Event: "assignment_confirm",
		Member: n.DisplayName, MemberID: memberID, FromUnit: n.FromName, ToUnit: n.ToName, Count: len(ids), At: n.At})
	return err
}

// Confirm toglie la scadenza di conferma: l'incarico resta. Lo fa chi amministra, il responsabile
// dell'unità dell'incarico o quello della nuova unità principale della persona.
func Confirm(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	if !engine.IsUUID(id) {
		return engine.ErrNotFound
	}
	q := identityrulessql.New(tx)
	p, err := q.PendingConfirmation(ctx, identityrulessql.PendingConfirmationParams{ID: id, ActsAsAdmin: engine.ActsAsAdmin(a), ActorMemberID: a.MemberID})
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !p.Allowed {
		return engine.ErrForbidden
	}
	if err := q.ClearConfirmation(ctx, id); err != nil {
		return err
	}
	return record(ctx, tx, a, "assignment.confirm", "role_assignment", id, &unitMemberAudit{UnitID: p.UnitID, MemberID: p.MemberID})
}

// Lapse revoca gli incarichi che nessuno ha confermato entro la data, e avvisa il responsabile
// dell'unità e la persona. Lo chiama il giro periodico.
func Lapse(ctx context.Context, tx pgx.Tx) (int, error) {
	q := identityrulessql.New(tx)
	list, err := q.LapsedConfirmations(ctx)
	if err != nil {
		return 0, err
	}
	for _, it := range list {
		if err := q.RevokeNotConfirmed(ctx, it.ID); err != nil {
			return 0, err
		}
		if err := record(ctx, tx, engine.Actor{}, "assignment.lapse", "role_assignment", it.ID,
			&unitMemberAudit{UnitID: it.UnitID, MemberID: it.MemberID}); err != nil {
			return 0, err
		}
		if _, err := notify.EmitDirectPayload(ctx, tx, notify.KindAccess, it.Notify, lapsedNotice{Event: "assignment_lapsed",
			Member: it.MemberName, MemberID: it.MemberID, Role: it.RoleName, Unit: it.UnitName}); err != nil {
			return 0, err
		}
	}
	return len(list), nil
}
