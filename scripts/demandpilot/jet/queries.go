// Package jetpilot costruisce le query con Jet e le esegue nella transazione pgx del chiamante.
package jetpilot

import (
	"context"

	pg "github.com/go-jet/jet/v2/postgres"
	"github.com/jackc/pgx/v5"

	"regia/pilot/contract"
	"regia/pilot/jet/table"
)

// Estimate conserva sia i campi nulli sia l'errore pgx.ErrNoRows.
func Estimate(ctx context.Context, tx pgx.Tx, id string) (contract.Estimate, error) {
	d := table.ExtDemand
	query, args := pg.SELECT(d.EstimateHighCents, d.Driver).
		FROM(d).
		WHERE(d.ElementID.EQ(pg.CAST(pg.String(id)).AS_UUID())).Sql()
	var result contract.Estimate
	err := tx.QueryRow(ctx, query, args...).Scan(&result.High, &result.Driver)
	return result, err
}

// Search omette i filtri vuoti e accetta una ricerca già protetta per ILIKE.
func Search(ctx context.Context, tx pgx.Tx, q string, limit int, ids []string) ([]contract.Unit, error) {
	u := table.OrgUnits
	filter := pg.NOT(u.Archived).AND(u.Kind.NOT_EQ(pg.String("team")))
	if q != "" {
		pattern := pg.String("%" + q + "%")
		filter = filter.AND(ilike(u.Name, pattern).OR(ilike(u.Code, pattern)))
	}
	if len(ids) != 0 {
		filter = filter.AND(pg.CAST(u.ID).AS_TEXT().EQ(pg.ANY(pg.StringArray(ids...))))
	}
	stmt := pg.SELECT(u.ID, u.Name, u.Kind, u.Code, u.ParentID).
		FROM(u).
		WHERE(filter).
		ORDER_BY(u.Name, u.ID)
	if limit != 0 {
		// LIMIT di Jet ignora i numeri negativi. Con FETCH FIRST li valuta PostgreSQL.
		stmt = stmt.FETCH_FIRST(pg.Int(int64(limit))).ROWS_ONLY()
	}
	query, args := stmt.Sql()
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[contract.Unit])
}

// Jet espone LIKE ma per ILIKE occorre indicare l'operatore PostgreSQL.
func ilike(column, pattern pg.StringExpression) pg.BoolExpression {
	return pg.BoolExp(pg.BinaryOperator(column, pattern, "ILIKE"))
}

// Visible delega il controllo di riservatezza alla funzione di Regia nel database.
func Visible(ctx context.Context, tx pgx.Tx, ref string) (bool, error) {
	e := table.Elements
	value := pg.String(ref)
	allowed := pg.BoolExp(pg.Func("conf_viewer_ok", e.ConfidentialRootID))
	match := pg.SELECT(pg.Int32(1)).FROM(e).WHERE(pg.AND(
		e.Ref.IN(value, pg.UPPER(value)),
		e.DeletedAt.IS_NULL(),
		pg.NOT(e.IsDraft),
		e.ConfidentialRootID.IS_NULL().OR(allowed),
	))
	query, args := pg.SELECT(pg.EXISTS(match)).Sql()
	var found bool
	err := tx.QueryRow(ctx, query, args...).Scan(&found)
	return found, err
}
