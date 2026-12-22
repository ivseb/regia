package approval

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
)

// Decisione d'ufficio (Decide, AdminDecides): chi amministra l'organizzazione decide un passo che non
// è suo. Perché resti difendibile serve una motivazione, e chi avrebbe deciso il passo lo viene a
// sapere subito: le persone del passo e i loro sostituti in servizio ricevono l'avviso con l'esito e
// la motivazione.

// notifyByAdmin avvisa chi avrebbe deciso il passo. Va chiamata prima di scrivere la decisione.
func notifyByAdmin(ctx context.Context, tx pgx.Tx, actor engine.Actor, stepID, requestID, elementID, stage, decision, reason string) error {
	if err := engine.QueueAdminReview(ctx, tx, actor, "approval.decision · "+stage, elementID, reason); err != nil {
		return err
	}
	// SQL testuale: compone candidatesSQL, condiviso con altri file e non esprimibile come query sqlc.
	rows, err := tx.Query(ctx, `
		with who as (select c.member_id from (`+candidatesSQL+`) c(member_id) where c.member_id is not null)
		select member_id::text from who
		union
		select d.to_member_id::text from delegations d
		where d.from_member_id in (select member_id from who) and d.scope in ('approvals', 'all')
		  and now() between d.valid_from and d.valid_to`, stepID)
	if err != nil {
		return err
	}
	members, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(members) == 0 {
		return err
	}
	event := "by_admin_approved"
	switch decision {
	case "rejected":
		event = "by_admin_rejected"
	case "deferred":
		event = "by_admin_deferred"
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindApproval, ElementID: elementID, ActorID: actor.MemberID, Members: members},
		byAdminNotice{Event: event, RequestID: requestID, Stage: stage, Reason: reason})
	return err
}
