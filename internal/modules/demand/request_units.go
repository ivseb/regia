package demand

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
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
	rows, err := requestsql.New(tx).ListRequestUnits(ctx, requestsql.ListRequestUnitsParams{Ids: ids, Kinds: requestUnitKinds})
	if err != nil {
		return nil, err
	}
	units := make([]RequestUnit, len(rows))
	for i, row := range rows {
		units[i] = RequestUnit(row)
	}
	return units, nil
}

// CanOpenRequests dice se la persona può aprire richieste, sull'organizzazione, dal portale o in una sua unità.
func CanOpenRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor) (bool, error) {
	if actor.Has(permWrite) || actor.Has("portal.submit") {
		return true, nil
	}
	units, err := RequestUnits(ctx, tx, actor)
	return len(units) > 0, err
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
	ok, err := requestsql.New(tx).IsRequestUnit(ctx, requestsql.IsRequestUnitParams{ID: unitID, Kinds: requestUnitKinds})
	if err == nil && !ok {
		err = engine.InvalidCode("validation.demand.request_unit", "unit_id", "scegli una società, una divisione o un reparto attivo")
	}
	return err
}
