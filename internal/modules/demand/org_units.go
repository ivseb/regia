package demand

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/demand/internal/requestsql"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
)

// OrgUnit è un'unità organizzativa dell'albero gestionale (società, divisione, reparto, programma); i team non compaiono qui.
type OrgUnit struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Kind     string  `json:"kind"`
	Code     *string `json:"code"`
	ParentID *string `json:"parent_id"`
}

// CreateOrgUnit crea un'unità dell'albero gestionale; solo chi amministra l'organizzazione
// (tenant.admin). Il tipo manca = reparto; i tipi ammessi sono società, divisione, reparto
// e programma. Scrive il registro d'audit.
func CreateOrgUnit(ctx context.Context, tx pgx.Tx, actor engine.Actor, u OrgUnit) (OrgUnit, error) {
	if !actor.Has("tenant.admin") {
		return u, engine.ErrForbidden
	}
	u.Name = strings.TrimSpace(u.Name)
	if u.Name == "" {
		return u, engine.InvalidCode("validation.name_required", "name", "il nome è obbligatorio")
	}
	if u.Kind == "" {
		u.Kind = "department"
	}
	switch u.Kind {
	case "company", "division", "department", "program":
	default:
		return u, engine.InvalidValue("kind", "tipo non ammesso")
	}
	u.ID = db.NewID()
	if err := requestsql.New(tx).CreateOrgUnit(ctx, requestsql.CreateOrgUnitParams(u)); err != nil {
		return u, err
	}
	return u, audit.Append(ctx, tx, audit.Event{Action: "org_unit.create", EntityType: "org_unit", EntityID: u.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP})
}

// SearchOrgUnits: come ListOrgUnits, con ricerca nel nome o nel codice (q già resa letterale per
// ilike), massimo di righe (0 = tutte) e restrizione a certi identificativi.
func SearchOrgUnits(ctx context.Context, tx pgx.Tx, q string, limit int, ids []string) ([]OrgUnit, error) {
	if ids == nil {
		ids = []string{} // NULL escluderebbe ogni riga
	}
	rows, err := requestsql.New(tx).SearchOrgUnits(ctx, requestsql.SearchOrgUnitsParams{
		Search: q, Ids: ids, MaxRows: int64(limit),
	})
	if err != nil {
		return nil, err
	}
	units := make([]OrgUnit, len(rows))
	for i, row := range rows {
		units[i] = OrgUnit(row)
	}
	return units, nil
}
