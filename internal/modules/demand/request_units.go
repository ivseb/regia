package demand

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
)

const (
	permWrite = "element.write"
	permOpen  = "request.open"
)

// opens: apre richieste sull'organizzazione. Chi usa il portale ha la sua strada, con le stesse regole.
func opens(actor engine.Actor) bool { return actor.Has(permWrite) || actor.Has(permOpen) }

// requestUnitKinds: le unità in cui si apre una richiesta. Team e programmi no: lì si lavora sugli
// elementi che ci sono, e i fornitori non ne aprono per l'organizzazione.
var requestUnitKinds = []string{"company", "division", "department"}

// RequestUnit è un'unità che si può scegliere come responsabile di una richiesta nuova.
type RequestUnit struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RequestUnits dà le unità in cui la persona apre richieste perché ci modifica (un direttore nella sua
// divisione) o perché ne fa parte e può aprirne (chiunque, nella società): società, divisioni e reparti. Chi
// le apre sull'organizzazione non ne ha bisogno e riceve un elenco vuoto.
func RequestUnits(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]RequestUnit, error) {
	ids := slices.Concat(actor.Units[permWrite], actor.Units[permOpen])
	if opens(actor) || len(ids) == 0 {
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
	if opens(actor) || actor.Has("portal.submit") {
		return true, nil
	}
	units, err := RequestUnits(ctx, tx, actor)
	return len(units) > 0, err
}

// checkCreate decide chi apre una richiesta. Senza unità: chi modifica o apre richieste
// sull'organizzazione, o chi usa il portale. Con un'unità: dev'essere una società, una divisione o un reparto
// attivo in cui la persona modifica o apre richieste.
func checkCreate(ctx context.Context, tx pgx.Tx, actor engine.Actor, unitID string) error {
	if unitID == "" {
		if opens(actor) || actor.Has("portal.submit") {
			return nil
		}
		return engine.ErrForbidden
	}
	if !actor.HasOn(permWrite, unitID) && !actor.HasOn(permOpen, unitID) {
		return engine.ErrForbidden
	}
	ok, err := requestsql.New(tx).IsRequestUnit(ctx, requestsql.IsRequestUnitParams{ID: unitID, Kinds: requestUnitKinds})
	if err == nil && !ok {
		err = engine.InvalidCode("validation.demand.request_unit", "unit_id", "scegli una società, una divisione o un reparto attivo")
	}
	return err
}
