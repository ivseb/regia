package config

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/controlsql"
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
func ConfAdminPending(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (rootID, rootKey string, err error) {
	if !ActsAsAdmin(actor) {
		return "", "", nil
	}
	row, err := controlsql.New(tx).ConfAdminPending(ctx, controlsql.ConfAdminPendingParams{ElementID: elementID, MemberID: actor.MemberID, Action: confAdminRead})
	rootID, rootKey = row.RootID, row.RootKey
	if err == pgx.ErrNoRows {
		return "", "", nil
	}
	return rootID, rootKey, err
}

// RecordConfAdminRead registra l'apertura d'ufficio di una richiesta riservata: senza motivazione
// (nel corpo o nell'intestazione X-Regia-Reason) risponde validation.by_admin_reason.
func RecordConfAdminRead(ctx context.Context, tx pgx.Tx, actor core.Actor, rootID, rootKey string) error {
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
	names, err := controlsql.New(tx).ConfAudienceNames(ctx, sqlval.OptionalString(rootID))
	if err != nil || len(names) == 0 {
		return rootKey
	}
	return rootKey + ": " + NamesShort(names)
}
