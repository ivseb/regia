package engine

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/fieldsql"
)

// Passaggi riservati a un ruolo (Reserved, transitions.go).
//
// Un passaggio con ruoli indicati lo esegue chi ha uno di quei ruoli sull'elemento. Prima chi non
// l'aveva non vedeva nulla: né il pulsante né a chi spettasse, e chi amministra, che pure può forzarlo
// (mayRun), non aveva modo di farlo dalla scheda. Ora la scheda li riceve a parte:
//
//   - chi amministra l'organizzazione li forza, come la decisione d'ufficio delle approvazioni: la
//     scheda chiede la motivazione (CommentRequired), i gate e le condizioni restano validi, l'audit
//     segna «override» con la motivazione. Il server non la pretende: script e integrazioni che
//     forzano da amministratore senza commento continuano a funzionare;
//   - gli altri leggono a chi spetta il passaggio.
//
// Restano fuori da Available: «Da fare», le board e le automazioni continuano a proporre a ciascuno
// solo i passaggi suoi.

// ReservedFor descrive a chi spetta un passaggio: i ruoli con chi li ricopre sull'elemento
// («Responsabile dell'incidente · Anna Moretti; Team»).
func ReservedFor(ctx context.Context, tx pgx.Tx, elementID string, roles []string) (string, error) {
	return fieldsql.New(tx).ReservedRoleLabel(ctx, fieldsql.ReservedRoleLabelParams{ElementID: elementID, Roles: roles})
}
