package grc

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"
)

// ScopeName: chiave e nome del perimetro, per «Cosa cambia». Tutta l'organizzazione non ne ha
// (l'interfaccia scrive «a tutta l'organizzazione»); un perimetro sparito resta senza nome.
func ScopeName(ctx context.Context, tx pgx.Tx, scope, target string) (ref, name string) {
	switch scope {
	case "tenant", "":
		return "", ""
	case "legal_entity":
		_ = tx.QueryRow(ctx, `select coalesce(code, ''), name from org_units where id::text = $1`, target).Scan(&ref, &name)
	default:
		_ = tx.QueryRow(ctx, `select e.ref, e.title from elements e
			join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where e.id::text = $1`, target).Scan(&ref, &name)
	}
	return ref, name
}

// decisionsSelect legge in JSON le decisioni di applicabilità di un oggetto (norma o controllo), nell'ordine
// stabile in cui si confrontano con la proposta; il filtro sull'oggetto si aggiunge in coda.
const decisionsSelect = `select coalesce(jsonb_agg(jsonb_build_object('scope', scope_kind, 'target', coalesce(target_element_id, target_org_unit_id)::text,
	'status', status, 'justification', coalesce(justification, '')) order by scope_kind, coalesce(target_element_id, target_org_unit_id)), '[]'::jsonb)
	from applicability where requirement_element_id is null and rule_key is null and `

// RequirementDecisions dà le decisioni di applicabilità in vigore di una norma, in JSON.
func RequirementDecisions(ctx context.Context, tx pgx.Tx, requirementID string) (json.RawMessage, error) {
	var cur json.RawMessage
	err := tx.QueryRow(ctx, decisionsSelect+`requirement_id::text = $1`, requirementID).Scan(&cur)
	return cur, err
}

// ControlDecisions dà le decisioni di applicabilità in vigore di un controllo (per id o riferimento), in JSON.
func ControlDecisions(ctx context.Context, tx pgx.Tx, controlRef string) (json.RawMessage, error) {
	var cur json.RawMessage
	err := tx.QueryRow(ctx, decisionsSelect+`control_element_id = (select e.id from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where e.id = element_ref_id($1))`, controlRef).Scan(&cur)
	return cur, err
}

// RequirementLabel è il nome di una norma con il suo quadro normativo, per «Cosa cambia».
func RequirementLabel(ctx context.Context, tx pgx.Tx, requirementID string) (string, error) {
	var n string
	err := tx.QueryRow(ctx, `select coalesce(f.name || ' ' || r.ref, r.ref) from requirements r join framework_versions v on v.id = r.version_id
		join frameworks f on f.id = v.framework_id where r.id::text = $1`, requirementID).Scan(&n)
	return n, err
}

// ControlTitle è il titolo di un controllo indicato per id o riferimento.
func ControlTitle(ctx context.Context, tx pgx.Tx, controlRef string) (string, error) {
	var n string
	err := tx.QueryRow(ctx, `select e.title from elements e join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id where e.id = element_ref_id($1)`, controlRef).Scan(&n)
	return n, err
}
