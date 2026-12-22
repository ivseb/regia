package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
)

// ownEpics: le epic che hanno il work package stesso come genitore. Sono le uniche che si staccano a mano: quelle
// che nascono dall'impatto della richiesta appartengono all'impatto.
func ownEpics(ctx context.Context, tx pgx.Tx, wpID string, epics []core.Ref) ([]string, error) {
	out := []string{}
	if len(epics) == 0 {
		return out, nil
	}
	ids := make([]string, len(epics))
	for i, e := range epics {
		ids[i] = e.ID
	}
	return suppliersql.New(tx).OwnEpics(ctx, suppliersql.OwnEpicsParams{Ids: ids, ParentID: &wpID})
}
