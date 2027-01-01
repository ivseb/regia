package handover

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/handover/internal/handoversql"
)

// Reassign passa a chi subentra ciò che si riassegna con un solo aggiornamento (controlli senza il modulo,
// team, spazi, unità, test da eseguire, richieste di audit) e dice quante righe sono passate.
func Reassign(ctx context.Context, tx pgx.Tx, kind, from, to string) (int, error) {
	q := handoversql.New(tx)
	var n int64
	var err error
	switch kind {
	case KindControl:
		n, err = q.ReassignControls(ctx, handoversql.ReassignControlsParams{FromID: from, ToID: to})
	case KindTeam:
		n, err = q.ReassignTeams(ctx, handoversql.ReassignTeamsParams{FromID: from, ToID: to})
	case KindSpace:
		n, err = q.ReassignSpaces(ctx, handoversql.ReassignSpacesParams{FromID: from, ToID: to})
	case KindTest:
		n, err = q.ReassignTestItems(ctx, handoversql.ReassignTestItemsParams{FromID: from, ToID: to})
	case KindAuditRequest:
		n, err = q.ReassignAuditRequests(ctx, handoversql.ReassignAuditRequestsParams{FromID: from, ToID: to})
	case KindUnit:
		n, err = q.ReassignUnits(ctx, handoversql.ReassignUnitsParams{FromID: from, ToID: to})
	}
	return int(n), err
}

// ActiveMemberName dà il nome di una persona attiva a cui si possono passare le consegne (non richiedenti,
// servizi o auditor); pgx.ErrNoRows se non esiste o non è idonea.
func ActiveMemberName(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	return handoversql.New(tx).ActiveMemberName(ctx, id)
}

// MoveBodies passa agli organi (non archiviati) il presidente e il segretario, e il seggio con lo stesso
// diritto di voto (se chi subentra già siede nell'organo il voto resta quello più ampio). Il presidente è sempre
// membro votante dell'organo.
func MoveBodies(ctx context.Context, tx pgx.Tx, from, to string) error {
	q := handoversql.New(tx)
	if err := q.MoveBodyChairs(ctx, handoversql.MoveBodyChairsParams{FromID: from, ToID: to}); err != nil {
		return err
	}
	if err := q.MoveBodySecretaries(ctx, handoversql.MoveBodySecretariesParams{FromID: from, ToID: to}); err != nil {
		return err
	}
	if err := q.MoveBodySeats(ctx, handoversql.MoveBodySeatsParams{FromID: from, ToID: to}); err != nil {
		return err
	}
	if err := q.SeatNewChairs(ctx, to); err != nil {
		return err
	}
	return q.DropBodySeats(ctx, from)
}

// MoveConfigOwners passa a chi subentra gli incarichi di gestore della configurazione (stesso ruolo, area o oggetto
// e scadenza) e revoca quelli di chi lascia; se chi subentra ha già lo stesso incarico non si raddoppia. Dice quanti
// ne ha chiusi.
func MoveConfigOwners(ctx context.Context, tx pgx.Tx, from, to, by, reason string) (int, error) {
	q := handoversql.New(tx)
	if err := q.CopyConfigOwners(ctx, handoversql.CopyConfigOwnersParams{FromID: from, ToID: to, By: by, Reason: reason}); err != nil {
		return 0, err
	}
	n, err := q.RevokeConfigOwners(ctx, handoversql.RevokeConfigOwnersParams{FromID: from, By: by, Reason: reason})
	return int(n), err
}

// MoveAssignments passa a chi subentra gli incarichi su un'unità (stesso ruolo, unità, sotto-unità e scadenza;
// se ne ha già uno uguale non si raddoppia) e revoca quelli di chi lascia, con il motivo. Dice quanti ne sono passati.
func MoveAssignments(ctx context.Context, tx pgx.Tx, from, to, by, reason string) (int, error) {
	q := handoversql.New(tx)
	if err := q.CopyUnitAssignments(ctx, handoversql.CopyUnitAssignmentsParams{FromID: from, ToID: to, By: by, Reason: reason}); err != nil {
		return 0, err
	}
	n, err := q.RevokeUnitAssignments(ctx, handoversql.RevokeUnitAssignmentsParams{FromID: from, By: by, Reason: reason})
	return int(n), err
}
