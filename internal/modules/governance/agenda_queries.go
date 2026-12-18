package governance

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

// MoveElementDates sposta inizio e scadenza di un elemento (non eliminato) alla stessa data.
func MoveElementDates(ctx context.Context, tx pgx.Tx, elementID string, date time.Time) error {
	_, err := tx.Exec(ctx, `update elements set start_at = $2, due_at = $2 where id = $1 and deleted_at is null`, elementID, date)
	return err
}

// HasOtherPendingAgendaItem dice se l'elemento ha già un punto senza esito all'ordine del giorno di un'altra
// seduta, pianificata o convocata, dello stesso organo.
func HasOtherPendingAgendaItem(ctx context.Context, tx pgx.Tx, elementID, bodyID, meetingID string) (bool, error) {
	var pending bool
	err := tx.QueryRow(ctx, `select exists (select 1 from meeting_items i join meetings m on m.tenant_id = i.tenant_id and m.id = i.meeting_id
		where i.element_id::text = $1 and i.outcome is null and m.body_id::text = $2 and m.id::text <> $3 and m.status in ('planned', 'convened'))`,
		elementID, bodyID, meetingID).Scan(&pending)
	return pending, err
}
