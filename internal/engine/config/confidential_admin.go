package config

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/internal/controlsql"
)

// Chi amministra vede sempre ogni richiesta riservata (confBypass), senza dire perché. La prima volta che ne apre una di
// cui non è nel pubblico resta traccia nella storia della richiesta e nel registro: chi la segue sa chi l'ha letta.

// confAdminRead è l'azione d'ufficio dell'apertura, una volta per persona e richiesta riservata.
const confAdminRead = "confidential.read"

// ConfAdminPending dice se l'attore apre l'elemento solo perché amministra e non l'ha ancora aperto
// prima: restituisce la richiesta riservata da cui l'elemento dipende, vuota altrimenti.
func ConfAdminPending(ctx context.Context, tx pgx.Tx, actor core.Actor, elementID string) (rootID string, err error) {
	if !ActsAsAdmin(actor) {
		return "", nil
	}
	rootID, err = controlsql.New(tx).ConfAdminPending(ctx, controlsql.ConfAdminPendingParams{ElementID: elementID, MemberID: actor.MemberID, Action: confAdminRead})
	if err == pgx.ErrNoRows {
		return "", nil
	}
	return rootID, err
}

// RecordConfAdminRead registra che chi amministra ha aperto una richiesta riservata.
func RecordConfAdminRead(ctx context.Context, tx pgx.Tx, actor core.Actor, rootID string) error {
	return RecordByAdmin(ctx, tx, actor, ByAdmin{
		Action:    confAdminRead,
		ElementID: rootID,
		Once:      true,
		Read:      true,
	})
}
