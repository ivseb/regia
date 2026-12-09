package approval

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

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
	var exists bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from approval_policies where stage = $1)`, stage).Scan(&exists); err != nil || exists {
		return false, err
	}
	normalize(&p)
	p.Outcomes = Policy{}.Outcomes
	raw, _ := json.Marshal(p)
	_, err := tx.Exec(ctx, `insert into approval_policies (tenant_id, id, name, stage, rules, updated_at)
		values (app_tenant(), $1, $2, $3, $4, now())`, db.NewID(), name, stage, raw)
	return err == nil, err
}
