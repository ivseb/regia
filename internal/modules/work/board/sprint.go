package board

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/work/internal/boardsql"
)

// Sprint come elementi (architecture.md §12, punto 2): tipo "sprint" nello spazio del team,
// date in start_at/due_at, obiettivo in ext_sprint, appartenenza con la relazione
// "pianificato in". Avvio e chiusura sono passaggi del processo dello sprint: le regole
// sprint_start e sprint_close fotografano l'impegno e spostano gli incompiuti.

// SprintsOf elenca gli sprint dello spazio: pianificati e attivi (e i chiusi con all).
func SprintsOf(ctx context.Context, tx pgx.Tx, spaceID string, all bool) ([]SprintRef, error) {
	rows, err := boardsql.New(tx).SprintsOf(ctx, boardsql.SprintsOfParams{SpaceID: spaceID, AllSprints: all})
	if err != nil {
		return nil, err
	}
	out := make([]SprintRef, len(rows))
	for i, r := range rows {
		out[i] = SprintRef(r)
	}
	return out, nil
}
