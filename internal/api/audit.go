package api

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/audit"
)

// Nomi degli oggetti del registro di audit: la voce
// mostrava «approval_step 01a238e8-…» e i dettagli in JSON. Qui si ritrovano chiave e nome
// dell'oggetto di ogni voce e degli identificativi scritti nei dettagli (persone, gruppi, ruoli,
// elementi…), così l'interfaccia scrive «Passo di approvazione · WEB-12 Rinnovo del portale» e
// «Persona: Anna Rossi». Valgono le regole di visibilità di sempre (RLS e riservatezza): un
// elemento riservato che chi legge non vede resta con il suo identificativo.

// auditEntity è un oggetto citato dal registro: chiave (vuota se non ne ha) e nome.
type auditEntity = audit.EntityLabel

// auditIDs raccoglie gli identificativi delle voci: l'oggetto e i valori dei dettagli che sono
// identificativi (anche negli elenchi).
func auditIDs(items []auditEntry) []string {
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

// auditEntities restituisce chiave e nome degli oggetti citati, per identificativo.
func auditEntities(ctx context.Context, tx pgx.Tx, items []auditEntry) (map[string]auditEntity, error) {
	ids := auditIDs(items)
	if len(ids) == 0 {
		return map[string]auditEntity{}, nil
	}
	return audit.EntityLabels(ctx, tx, ids)
}
