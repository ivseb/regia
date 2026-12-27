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
	// Chi apre richieste per tutta la società le apre anche per il reparto in cui lavora.
	home, err := homeUnits(ctx, tx, actor.MemberID)
	if err != nil || len(units) == 0 {
		return units, err
	}
	for _, u := range home {
		if !slices.Contains(units, u) {
			units = append(units, u)
		}
	}
	return units, nil
}

func homeUnits(ctx context.Context, tx pgx.Tx, memberID string) ([]RequestUnit, error) {
	if memberID == "" {
		return nil, nil
	}
	rows, err := requestsql.New(tx).ListHomeUnits(ctx, memberID)
	if err != nil {
		return nil, err
	}
	units := make([]RequestUnit, len(rows))
	for i, row := range rows {
		units[i] = RequestUnit(row)
	}
	return units, nil
}

// HomeUnit dà il reparto della persona se è uno solo, altrimenti vuoto: vale per le richieste che nascono senza un modulo
// in cui chiederlo.
func HomeUnit(ctx context.Context, tx pgx.Tx, memberID string) (string, error) {
	mine, err := homeUnits(ctx, tx, memberID)
	if err != nil || len(mine) != 1 {
		return "", err
	}
	return mine[0].ID, nil
}

// OwnerUnits è ciò che serve per chiedere, quando si crea un elemento, quale unità ne risponde.
type OwnerUnits struct {
	// Mine: le divisioni e i reparti della persona. Con uno solo la risposta è già proposta.
	Mine []RequestUnit `json:"mine"`
	// CompanyID: la società, per ciò che è di tutti; vuoto se l'organizzazione non ce l'ha.
	CompanyID string `json:"company_id,omitempty"`
}

// OwnerUnitsOf dà le unità da proporre; nil dove non ci sono divisioni o reparti, e allora la domanda non si fa.
func OwnerUnitsOf(ctx context.Context, tx pgx.Tx, memberID string) (*OwnerUnits, error) {
	shape, err := requestsql.New(tx).OwnerUnitShape(ctx)
	if err != nil || !shape.Asks {
		return nil, err
	}
	mine, err := homeUnits(ctx, tx, memberID)
	if err != nil {
		return nil, err
	}
	return &OwnerUnits{Mine: append([]RequestUnit{}, mine...), CompanyID: shape.CompanyID}, nil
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
// attivo in cui la persona modifica o apre richieste, oppure il reparto in cui lavora.
func checkCreate(ctx context.Context, tx pgx.Tx, actor engine.Actor, unitID string) error {
	if unitID == "" {
		if opens(actor) || actor.Has("portal.submit") {
			return nil
		}
		return engine.ErrForbidden
	}
	if !actor.HasOn(permWrite, unitID) && !actor.HasOn(permOpen, unitID) {
		units, err := RequestUnits(ctx, tx, actor)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(units, func(u RequestUnit) bool { return u.ID == unitID }) {
			return engine.ErrForbidden
		}
	}
	ok, err := requestsql.New(tx).IsRequestUnit(ctx, requestsql.IsRequestUnitParams{ID: unitID, Kinds: requestUnitKinds})
	if err == nil && !ok {
		err = engine.InvalidCode("validation.demand.request_unit", "unit_id", "scegli una società, una divisione o un reparto attivo")
	}
	return err
}
