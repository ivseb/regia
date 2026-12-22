package governance

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/governance/internal/govsql"
)

// MoveElementDates sposta inizio e scadenza di un elemento (non eliminato) alla stessa data.
func MoveElementDates(ctx context.Context, tx pgx.Tx, elementID string, date time.Time) error {
	return govsql.New(tx).MoveElementDates(ctx, govsql.MoveElementDatesParams{ID: elementID, Date: &date})
}

// HasOtherPendingAgendaItem dice se l'elemento ha già un punto senza esito all'ordine del giorno di un'altra
// seduta, pianificata o convocata, dello stesso organo.
func HasOtherPendingAgendaItem(ctx context.Context, tx pgx.Tx, elementID, bodyID, meetingID string) (bool, error) {
	return govsql.New(tx).HasOtherPendingAgendaItem(ctx, govsql.HasOtherPendingAgendaItemParams{ElementID: elementID, BodyID: bodyID, MeetingID: meetingID})
}
