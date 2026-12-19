package engine

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/sqlval"
)

// Chi amministra vede ogni richiesta riservata (confBypass), ma aprirne una di cui non è nel pubblico è
// un'azione d'ufficio: la prima volta scrive perché, l'apertura resta nella storia della richiesta
// riservata e nel registro, e un altro amministratore la riesamina (admin_reviews). Elenchi e conteggi
// non chiedono nulla: la motivazione si chiede quando si apre la scheda.

// confAdminRead è l'azione d'ufficio dell'apertura, una volta per persona e richiesta riservata.
const confAdminRead = "confidential.read"

// ConfAdminPending dice se l'attore apre l'elemento solo perché amministra e non l'ha ancora aperto
// d'ufficio: restituisce la richiesta riservata da cui l'elemento dipende (id e chiave), vuota altrimenti.
func ConfAdminPending(ctx context.Context, tx pgx.Tx, actor Actor, elementID string) (rootID, rootKey string, err error) {
	if !ActsAsAdmin(actor) {
		return "", "", nil
	}
	err = tx.QueryRow(ctx, `select r.id::text, coalesce(r.ref, '')
		from elements e join elements r on r.id = e.confidential_root_id
		where e.id = $1
		  -- il pubblico di conf_can_see senza org_privileged, che fa passare chi amministra
		  and r.reporter_id is distinct from $2::uuid and r.created_by is distinct from $2::uuid
		  and not element_assigned(r.id, $2::uuid)
		  and not exists (select 1 from element_visibility ev where ev.element_id = r.id
		    and (ev.member_id = $2::uuid or ev.group_id in (select member_groups($2::uuid))))
		  and not conf_shared_ok(e.shared_read, $2::uuid)
		  and not exists (select 1 from activities a where a.element_id = r.id and a.kind = 'by_admin'
		    and a.field_key = $3 and a.actor_id = $2::uuid)`,
		elementID, actor.MemberID, confAdminRead).Scan(&rootID, &rootKey)
	if err == pgx.ErrNoRows {
		return "", "", nil
	}
	return rootID, rootKey, err
}

// RecordConfAdminRead registra l'apertura d'ufficio di una richiesta riservata: senza motivazione
// (nel corpo o nell'intestazione X-Regia-Reason) risponde validation.by_admin_reason.
func RecordConfAdminRead(ctx context.Context, tx pgx.Tx, actor Actor, rootID, rootKey string) error {
	return RecordByAdmin(ctx, tx, actor, ByAdmin{
		Action:     confAdminRead,
		ElementID:  rootID,
		InPlaceOf:  confAudienceLabel(ctx, tx, rootID, rootKey),
		NeedReason: true,
		Once:       true,
	})
}

// confAudienceLabel descrive chi vede la richiesta riservata, per il dialogo e la storia.
func confAudienceLabel(ctx context.Context, tx pgx.Tx, rootID, rootKey string) string {
	var names []string
	if err := tx.QueryRow(ctx, `select coalesce(array_agg(n order by n), '{}') from (
		select m.display_name n from element_visibility v join members m on m.id = v.member_id where v.element_id = $1
		union select g.name from element_visibility v join groups g on g.id = v.group_id where v.element_id = $1) x`,
		sqlval.Nullable(rootID)).Scan(&names); err != nil || len(names) == 0 {
		return rootKey
	}
	return rootKey + ": " + NamesShort(names)
}
