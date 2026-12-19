package identityrules

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Unplaced è un reparto dell'IdP che non corrisponde a nessuna unità, con le persone che lo portano.
type Unplaced struct {
	Value  string   `json:"value"`
	Count  int      `json:"count"`
	People []string `json:"people"`
}

// UnplacedQueue elenca i reparti da collocare, raggruppati per valore (senza badare alle maiuscole).
func UnplacedQueue(ctx context.Context, tx pgx.Tx) ([]Unplaced, error) {
	rows, err := tx.Query(ctx, `select min(btrim(m.idp_department)), count(*)::int,
		(array_agg(m.display_name order by m.display_name))[1:5]
		from members m where m.status = 'active' and m.member_type = 'standard'
		and btrim(coalesce(m.idp_department, '')) <> '' and idp_match_unit(m.idp_department) is null
		group by lower(btrim(m.idp_department)) order by 2 desc, 1 limit 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Unplaced{}
	for rows.Next() {
		var u Unplaced
		if err := rows.Scan(&u.Value, &u.Count, &u.People); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Locate aggiunge il reparto agli alias dell'unità e ricolloca tutte le persone che lo portano
// (poi le regole si riconciliano da sole). Restituisce quante persone ha ricollocato.
func Locate(ctx context.Context, tx pgx.Tx, a engine.Actor, value, unitID string) (int, error) {
	if !engine.ActsAsAdmin(a) {
		return 0, engine.ErrForbidden
	}
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 200 || !engine.IsUUID(unitID) {
		return 0, engine.InvalidCode("validation.idp_queue.value", "value", "reparto o unità non validi")
	}
	var matched *string
	var okUnit bool
	if err := tx.QueryRow(ctx, `select idp_match_unit($1)::text,
		exists (select from org_units where id = $2 and not archived and kind <> 'supplier')`, value, unitID).Scan(&matched, &okUnit); err != nil {
		return 0, err
	}
	if !okUnit {
		return 0, engine.InvalidCode("validation.idp_queue.unit", "unit_id", "l'unità non c'è o non si può usare")
	}
	if matched != nil {
		return 0, engine.InvalidCode("validation.idp_queue.value", "value", "il reparto ha già un'unità")
	}
	if _, err := tx.Exec(ctx, `update org_units set idp_aliases = array_append(idp_aliases, $2) where id = $1`, unitID, value); err != nil {
		return 0, err
	}
	rows, err := tx.Query(ctx, `select id::text from members where lower(btrim(idp_department)) = lower($1)`, value)
	if err != nil {
		return 0, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return 0, err
	}
	if err := Sync(ctx, tx, ids); err != nil {
		return 0, err
	}
	return len(ids), record(ctx, tx, a, "idp.queue.locate", "org_unit", unitID, map[string]any{"people": len(ids)})
}
