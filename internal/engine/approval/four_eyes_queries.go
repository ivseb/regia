package approval

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/approval/internal/approvalsql"
)

// stageState è lo stato attuale della politica di uno stage; le regole mancano finché la politica non esiste.
type stageState struct {
	Version int32           `json:"version"`
	Rules   json.RawMessage `json:"rules,omitempty"`
}

// StageCurrent è lo stato attuale della politica con quello stage: versione e regole. Senza riga
// (la politica nasce alla prima modifica) la versione è 0.
func StageCurrent(ctx context.Context, tx pgx.Tx, stage string) (any, error) {
	row, err := approvalsql.New(tx).StageCurrent(ctx, stage)
	if errors.Is(err, pgx.ErrNoRows) {
		return stageState{}, nil
	}
	return stageState{Version: row.Version, Rules: row.Rules}, err
}

// PolicyName è il nome della politica con quell'identificativo.
func PolicyName(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	return approvalsql.New(tx).PolicyName(ctx, id)
}

// PolicyCurrentVersion è la versione corrente della politica con quell'identificativo (UUID).
func PolicyCurrentVersion(ctx context.Context, tx pgx.Tx, id string) (int, error) {
	v, err := approvalsql.New(tx).PolicyCurrentVersion(ctx, id)
	return int(v), err
}

// ActiveStagePolicy legge identificativo e regole della politica attiva di uno stage (a parità, quella
// non legata a un tipo viene dopo). Restituisce pgx.ErrNoRows se non c'è.
func ActiveStagePolicy(ctx context.Context, tx pgx.Tx, stage string) (id string, rules json.RawMessage, err error) {
	row, err := approvalsql.New(tx).ActiveStagePolicy(ctx, stage)
	return row.ID, row.Rules, err
}
