package auth

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/auth/internal/authsql"
)

// externalPermissions sono i permessi d'organizzazione di una persona esterna: solo quelli dei ruoli segnati
// «assegnabile a un esterno sull'organizzazione» (il revisore esterno), tenuti di persona, con una scadenza
// che rispetta il limite del ruolo. Un altro ruolo, anche se qualcuno lo ha dato lo stesso (un import, una regola
// dell'IdP), non conta: è il tetto degli esterni.
func externalPermissions(ctx context.Context, tx pgx.Tx, memberID string) ([]string, error) {
	return authsql.New(tx).ExternalPermissions(ctx, memberID)
}
