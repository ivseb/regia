package engine

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
)

// MemberDisplayName è il nome visibile del membro con quell'identificativo.
func MemberDisplayName(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var n string
	err := tx.QueryRow(ctx, `select display_name from members where id::text = $1`, id).Scan(&n)
	return n, err
}

// StakeholderRoleName è il nome del ruolo con quella chiave.
func StakeholderRoleName(ctx context.Context, tx pgx.Tx, key string) (string, error) {
	var n string
	err := tx.QueryRow(ctx, `select name from roles where 'object' = any(scopes) and key = $1`, key).Scan(&n)
	return n, err
}

// ProcessName è il nome del processo indicato per chiave o identificativo.
func ProcessName(ctx context.Context, tx pgx.Tx, keyOrID string) (string, error) {
	var n string
	err := tx.QueryRow(ctx, `select name from process_definitions where key = $1 or id::text = $1`, keyOrID).Scan(&n)
	return n, err
}

// ProcessDraft è la bozza di un processo: versione, numero, impronta e definizione.
type ProcessDraft struct {
	ID, Hash string
	Number   int
	Raw      json.RawMessage
}

// LoadProcessDraft legge la bozza del processo indicato per chiave o identificativo; nil se non ce n'è.
func LoadProcessDraft(ctx context.Context, tx pgx.Tx, keyOrID string) (*ProcessDraft, error) {
	var d ProcessDraft
	err := tx.QueryRow(ctx, `select v.id::text, v.number, md5(v.definition::text), v.definition from process_versions v
		join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
		where (p.key = $1 or p.id::text = $1) and v.status = 'draft'`, keyOrID).Scan(&d.ID, &d.Number, &d.Hash, &d.Raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return &d, err
}

// PublishedProcessNumber è il numero della versione in vigore del processo (0 se mai pubblicato).
func PublishedProcessNumber(ctx context.Context, tx pgx.Tx, keyOrID string) (int, error) {
	var n int
	err := tx.QueryRow(ctx, `select coalesce(max(v.number), 0) from process_versions v join process_definitions p on p.tenant_id = v.tenant_id and p.id = v.process_id
		where (p.key = $1 or p.id::text = $1) and v.status = 'published'`, keyOrID).Scan(&n)
	return n, err
}

// ProcessVersionDefinition legge la definizione (JSON) di una versione di processo.
func ProcessVersionDefinition(ctx context.Context, tx pgx.Tx, versionID string) ([]byte, error) {
	var raw []byte
	err := tx.QueryRow(ctx, `select definition from process_versions where id = $1`, versionID).Scan(&raw)
	return raw, err
}
