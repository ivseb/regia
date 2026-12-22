package config

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/controlsql"
)

// MemberDisplayName è il nome visibile del membro con quell'identificativo.
func MemberDisplayName(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	return controlsql.New(tx).MemberDisplayName(ctx, id)
}

// StakeholderRoleName è il nome del ruolo con quella chiave.
func StakeholderRoleName(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	return controlsql.New(tx).StakeholderRoleName(ctx, key)
}

// ProcessName è il nome del processo indicato per chiave o identificativo.
func ProcessName(ctx context.Context, tx pgx.Tx, keyOrID string) (string, error) {
	return controlsql.New(tx).ProcessName(ctx, keyOrID)
}

// ProcessDraft è la bozza di un processo: versione, numero, impronta e definizione.
type ProcessDraft struct {
	ID, Hash string
	Number   int
	Raw      json.RawMessage
}

// LoadProcessDraft legge la bozza del processo indicato per chiave o identificativo; nil se non ce n'è.
func LoadProcessDraft(ctx context.Context, tx pgx.Tx, keyOrID string) (*ProcessDraft, error) {
	d, err := controlsql.New(tx).ProcessDraft(ctx, keyOrID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &ProcessDraft{ID: d.ID, Hash: d.Hash, Number: int(d.Number), Raw: d.Definition}, err
}

// PublishedProcessNumber è il numero della versione in vigore del processo (0 se mai pubblicato).
func PublishedProcessNumber(ctx context.Context, tx pgx.Tx, keyOrID string) (int, error) {
	n, err := controlsql.New(tx).PublishedProcessNumber(ctx, keyOrID)
	return int(n), err
}

// ProcessVersionDefinition legge la definizione (JSON) di una versione di processo.
func ProcessVersionDefinition(ctx context.Context, tx pgx.Tx, versionID string) ([]byte, error) {
	return controlsql.New(tx).ProcessVersionDefinition(ctx, versionID)
}
