package demand

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

const permWrite = "element.write"

// requestUnitKinds: le unità in cui si apre una richiesta. Team e programmi no: lì si lavora sugli
// elementi che ci sono, e i fornitori non ne aprono per l'organizzazione.
var requestUnitKinds = []string{"company", "division", "department"}

// RequestUnit è un'unità che si può scegliere come responsabile di una richiesta nuova.
type RequestUnit struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RequestUnits dà le unità in cui apre richieste chi modifica solo per incarico su unità (un direttore
// nella sua divisione): società, divisioni e reparti del suo perimetro di modifica. Chi modifica
// sull'organizzazione non ne ha bisogno e riceve un elenco vuoto.
func RequestUnits(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]RequestUnit, error) {
	ids := actor.Units[permWrite]
	if actor.Has(permWrite) || len(ids) == 0 {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select id::text, name from org_units
		where id = any($1::uuid[]) and kind = any($2::text[]) and not archived
		order by name`, ids, requestUnitKinds)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[RequestUnit])
}

// checkCreate decide chi apre una richiesta. Senza unità: chi modifica sull'organizzazione o chi usa il
// portale. Con un'unità: dev'essere una società, una divisione o un reparto attivo in cui la persona
// modifica (chi modifica sull'organizzazione le può scegliere tutte).
func checkCreate(ctx context.Context, tx pgx.Tx, actor engine.Actor, unitID string) error {
	if unitID == "" {
		if actor.Has(permWrite) || actor.Has("portal.submit") {
			return nil
		}
		return engine.ErrForbidden
	}
	if !actor.HasOn(permWrite, unitID) {
		return engine.ErrForbidden
	}
	var ok bool
	err := tx.QueryRow(ctx, `select exists (select from org_units
		where id::text = $1 and kind = any($2::text[]) and not archived)`, unitID, requestUnitKinds).Scan(&ok)
	if err == nil && !ok {
		err = engine.InvalidCode("validation.demand.request_unit", "unit_id", "scegli una società, una divisione o un reparto attivo")
	}
	return err
}
