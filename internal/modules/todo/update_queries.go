package todo

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/notify"
	"regia/internal/modules/todo/internal/todosql"
	"regia/internal/platform/sqlval"
)

// UpdateAsks legge gli aggiornamenti dello status report chiesti al membro (PMO o sponsor) negli ultimi 60 giorni
// e non ancora soddisfatti da uno status report inviato dopo la richiesta; le più vecchie restano nelle notifiche.
func UpdateAsks(ctx context.Context, tx pgx.Tx, memberID string) ([]Item, error) {
	if memberID == "" {
		return nil, nil
	}
	rows, err := todosql.New(tx).UpdateAsks(ctx, todosql.UpdateAsksParams{MemberID: memberID, Kind: notify.KindReport})
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, r := range rows {
		since := r.CreatedAt
		out = append(out, Item{Kind: "update_asked", ID: r.ID, Key: sqlval.Deref(r.Ref), Title: r.Title, By: r.RequestedBy, Note: r.Quote, Since: &since})
	}
	return out, nil
}
