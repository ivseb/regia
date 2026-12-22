package identityrules

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/identityrules/internal/identityrulessql"
)

// Unplaced è un reparto dell'IdP che non corrisponde a nessuna unità, con le persone che lo portano.
type Unplaced struct {
	Value  string   `json:"value"`
	Count  int      `json:"count"`
	People []string `json:"people"`
}

// UnplacedQueue elenca i reparti da collocare, raggruppati per valore (senza badare alle maiuscole).
func UnplacedQueue(ctx context.Context, tx pgx.Tx) ([]Unplaced, error) {
	rows, err := identityrulessql.New(tx).UnplacedQueue(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Unplaced, len(rows))
	for i, r := range rows {
		out[i] = Unplaced{Value: r.Value, Count: int(r.PeopleCount), People: r.People}
	}
	return out, nil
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
	q := identityrulessql.New(tx)
	check, err := q.LocateCheck(ctx, identityrulessql.LocateCheckParams{Value: value, UnitID: unitID})
	if err != nil {
		return 0, err
	}
	if !check.UnitOk {
		return 0, engine.InvalidCode("validation.idp_queue.unit", "unit_id", "l'unità non c'è o non si può usare")
	}
	if check.Matched != nil {
		return 0, engine.InvalidCode("validation.idp_queue.value", "value", "il reparto ha già un'unità")
	}
	if err := q.AddUnitAlias(ctx, identityrulessql.AddUnitAliasParams{UnitID: unitID, Value: value}); err != nil {
		return 0, err
	}
	ids, err := q.MembersOfDepartment(ctx, value)
	if err != nil {
		return 0, err
	}
	if err := Sync(ctx, tx, ids); err != nil {
		return 0, err
	}
	return len(ids), record(ctx, tx, a, "idp.queue.locate", "org_unit", unitID, &locateAudit{People: len(ids)})
}
