package approval

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval/internal/policysql"
	"regia/internal/platform/db"
)

// EnsureStagePolicy crea la politica di un'area che nasce con il modulo (accettazione del business
// sui test) se non c'è ancora una politica attiva per la fase: con le regole indicate. Non cambia
// una politica già scritta, nemmeno disattivata, e dice se ha creato qualcosa. Il nome è quello
// delle politiche che si creano alla prima modifica (creatableStages).
func EnsureStagePolicy(ctx context.Context, tx pgx.Tx, stage string, p Policy) (bool, error) {
	name, ok := creatableStages[stage]
	if !ok {
		return false, nil
	}
	q := policysql.New(tx)
	if exists, err := q.StagePolicyExists(ctx, stage); err != nil || exists {
		return false, err
	}
	normalize(&p)
	p.Outcomes = Policy{}.Outcomes
	raw, _ := json.Marshal(p)
	err := q.InsertEnsuredStagePolicy(ctx, policysql.InsertEnsuredStagePolicyParams{ID: db.NewID(), Name: name, Stage: stage, Rules: raw})
	return err == nil, err
}
