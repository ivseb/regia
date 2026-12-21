package audit

import (
	"context"
	"slices"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// AuditEntity è un oggetto citato dal registro: chiave (vuota se non ne ha) e nome.
type AuditEntity = audit.EntityLabel

// auditIDs raccoglie gli identificativi delle voci: l'oggetto e i valori dei dettagli che sono
// identificativi (anche negli elenchi).
func auditIDs(items []AuditEntry) []string {
	out := []string{}
	add := func(v any) {
		if s, ok := v.(string); ok && engine.IsUUID(s) && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	for _, it := range items {
		if it.EntityID != nil {
			add(*it.EntityID)
		}
		for _, v := range it.Payload {
			if list, ok := v.([]any); ok {
				for _, x := range list {
					add(x)
				}
				continue
			}
			add(v)
		}
		if len(out) > 2000 {
			break
		}
	}
	return out
}

// AuditEntities restituisce chiave e nome degli oggetti citati, per identificativo.
func AuditEntities(ctx context.Context, tx pgx.Tx, items []AuditEntry) (map[string]AuditEntity, error) {
	ids := auditIDs(items)
	if len(ids) == 0 {
		return map[string]AuditEntity{}, nil
	}
	return audit.EntityLabels(ctx, tx, ids)
}
