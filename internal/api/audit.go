package api

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Nomi degli oggetti del registro di audit (quinta ondata di correzioni di usabilità): la voce
// mostrava «approval_step 01a238e8-…» e i dettagli in JSON. Qui si ritrovano chiave e nome
// dell'oggetto di ogni voce e degli identificativi scritti nei dettagli (persone, gruppi, ruoli,
// elementi…), così l'interfaccia scrive «Passo di approvazione · WEB-12 Rinnovo del portale» e
// «Persona: Anna Rossi». Valgono le regole di visibilità di sempre (RLS e riservatezza): un
// elemento riservato che chi legge non vede resta con il suo identificativo.

// auditEntity è un oggetto citato dal registro: chiave (vuota se non ne ha) e nome.
type auditEntity struct {
	Key  string `json:"key,omitempty"`
	Name string `json:"name"`
}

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
	out := map[string]auditEntity{}
	ids := auditIDs(items)
	if len(ids) == 0 {
		return out, nil
	}
	const elementOf = `join elements e on e.tenant_id = x.tenant_id and e.id = x.element_id and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id`
	rows, err := tx.Query(ctx, `
		select e.id::text, e.ref, e.title from elements e
		  join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		  where e.id = any($1::uuid[]) and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		union all select st.id::text, e.ref, e.title from approval_steps st
		  join approval_requests x on x.tenant_id = st.tenant_id and x.id = st.request_id `+elementOf+`
		  where st.id = any($1::uuid[])
		union all select x.id::text, e.ref, e.title from approval_requests x `+elementOf+` where x.id = any($1::uuid[])
		union all select x.id::text, '', x.title from approval_requests x where x.id = any($1::uuid[]) and x.element_id is null and x.title <> ''
		union all select st.id::text, '', x.title from approval_steps st join approval_requests x on x.tenant_id = st.tenant_id and x.id = st.request_id
		  where st.id = any($1::uuid[]) and x.element_id is null and x.title <> ''
		union all select id::text, '', display_name from members where id = any($1::uuid[])
		union all select id::text, '', name from groups where id = any($1::uuid[])
		union all select id::text, coalesce(key, ''), name from roles where id = any($1::uuid[])
		union all select id::text, '', name from teams where id = any($1::uuid[])
		union all select id::text, key, name from process_definitions where id = any($1::uuid[])
		union all select id::text, key, name from spaces where id = any($1::uuid[])
		union all select id::text, coalesce(code, ''), name from org_units where id = any($1::uuid[])
		union all select id::text, '', title from config_proposals where id = any($1::uuid[])
		union all select id::text, key, name from kb_templates where id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	var id, key, name string
	if _, err := pgx.ForEachRow(rows, []any{&id, &key, &name}, func() error {
		if _, ok := out[id]; !ok {
			out[id] = auditEntity{Key: key, Name: name}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}
