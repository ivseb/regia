package engine

import (
	"context"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Chiavi degli elementi (migrazione 0230, docs/come-funziona.md «Chiave»).
//
// La chiave è un dato salvato (elements.ref), assegnato dal database quando l'elemento riceve il
// numero (trigger elements_assign_ref). Il tipo principale di ogni spazio, il lavoro dei team e i
// tipi creati dagli amministratori hanno la chiave dello spazio (DEM-12, WEB-40); i tipi
// secondari standard hanno un prefisso fisso con una numerazione propria per organizzazione
// (WP-3, IMP-8). Le chiavi di prima di una rinumerazione restano come alias (element_key_aliases)
// e portano ancora all'elemento.

// RefPrefixes è la mappa unica dei prefissi fissi: tipo standard → prefisso. Non si cambia
// dall'interfaccia; la migrazione 0230 ne ha una copia per le organizzazioni già esistenti.
var RefPrefixes = map[string]string{
	"impact":          "IMP",
	"requirement":     "REQ",
	"review":          "VAL",
	"exception":       "DER",
	"program":         "PRG",
	"work_package":    "WP",
	"plan_activity":   "ATT",
	"milestone":       "MS",
	"change_request":  "CR",
	"deliverable":     "DLV",
	"progress_claim":  "SAL",
	"bia":             "BIA",
	"capability":      "CAP",
	"logical_asset":   "AST",
	"resilience_test": "TRS",
	"evidence":        "EVI",
	"sprint":          "SPR",
	"test_case":       "TC",
	"change_model":    "MCS",
	"security_test":   "PT",
}

// ReservedSpaceKey dice se una chiave di spazio è riservata ai prefissi dei tipi: uno spazio
// «TC» darebbe alle sue story le chiavi dei casi di test.
func ReservedSpaceKey(key string) bool {
	key = strings.ToUpper(strings.TrimSpace(key))
	for _, p := range RefPrefixes {
		if p == key {
			return true
		}
	}
	return false
}

// EnsureRefPrefixes dà il prefisso fisso ai tipi standard dell'organizzazione che non l'hanno
// ancora (tenant nuovo, modulo attivato dopo). Idempotente; ha la forma di un provisioner.
func EnsureRefPrefixes(ctx context.Context, tx pgx.Tx, _ string) error {
	keys := make([]string, 0, len(RefPrefixes))
	for k := range RefPrefixes {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	rows, err := tx.Query(ctx, `select id::text, key from element_types where tenant_id = app_tenant() and ref_prefix is null and key = any($1) order by key`, keys)
	if err != nil {
		return err
	}
	type pending struct{ id, key string }
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (pending, error) {
		var p pending
		err := r.Scan(&p.id, &p.key)
		return p, err
	})
	if err != nil {
		return err
	}
	for _, p := range list {
		if err := applyRefPrefix(ctx, tx, p.id, RefPrefixes[p.key]); err != nil {
			return err
		}
	}
	return nil
}

// applyRefPrefix assegna il prefisso a un tipo (con la rinumerazione dei suoi elementi, se ne ha).
// Uno spazio con la chiave uguale al prefisso viene rinominato (space_release_key, migrazione
// 0230); dopo la migrazione non ce ne sono, perché quelle chiavi di spazio sono riservate.
func applyRefPrefix(ctx context.Context, tx pgx.Tx, typeID, prefix string) error {
	_, err := tx.Exec(ctx, `select element_type_apply_ref_prefix(app_tenant(), $1::uuid, $2)`, typeID, prefix)
	return err
}

// AuxNumberBase è l'inizio della fascia riservata di elements.number per i tipi con prefisso proprio: il numero
// resta unico nello spazio ma non tocca il contatore delle chiavi dello spazio (migrazione 0290).
const AuxNumberBase int64 = 1_000_000_000

// ensureTypeRefPrefix: alla creazione, un tipo standard senza prefisso lo riceve (tenant
// preparato con una parte dei moduli, tipo aggiunto da un aggiornamento).
func ensureTypeRefPrefix(ctx context.Context, tx pgx.Tx, t *TypeInfo) error {
	if t.RefPrefix != "" {
		return nil
	}
	p := RefPrefixes[t.Key]
	if p == "" {
		return nil
	}
	if err := applyRefPrefix(ctx, tx, t.ID, p); err != nil {
		return err
	}
	return tx.QueryRow(ctx, `select coalesce(ref_prefix, '') from element_types where id = $1`, t.ID).Scan(&t.RefPrefix)
}

// PreviousKeys sono le chiavi che l'elemento aveva prima (alias), dalla più vecchia.
func PreviousKeys(ctx context.Context, tx pgx.Tx, elementID string) ([]string, error) {
	rows, err := tx.Query(ctx, `select alias from element_key_aliases where element_id = $1 order by created_at, alias`, elementID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
