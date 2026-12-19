package engine

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/i18n"
)

// AreaItems restringe prima della paginazione. La sintesi pubblica di un'altra
// area resta nella vista dedicata e non diventa un risultato di dettaglio.
func AreaItems(ctx context.Context, tx pgx.Tx, a Actor, area string) ([]string, error) {
	if area == "" || area == "all" {
		return nil, nil
	}
	if !IsUUID(area) {
		return nil, InvalidValue("area", "%s", i18n.Tc(ctx, "areas.invalid"))
	}
	// Il perimetro di un'unità lo applicano già le regole di riga del database: qui servono solo le sintesi
	// pubblicate di un programma.
	var program bool
	if err := tx.QueryRow(ctx, `select exists (select from org_units where id = $1 and kind = 'program')`, area).Scan(&program); err != nil || !program {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select p.element_id from area_publications p
 join live_programs() w on w.id=p.area_id
 join live_programs() v on v.id=$1
 where ($3 or v.id in(select area_id from area_duties($2)))
 and (p.area_id=v.id or exists(select from area_participants x where x.element_id=p.element_id and x.area_id=v.id))`,
		area, a.MemberID, a.Has("tenant.admin"))
	if err != nil {
		return nil, err
	}
	items, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if items == nil {
		items = []string{}
	}
	return items, err
}
