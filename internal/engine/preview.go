package engine

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Un modulo dichiara i soli fatti che sa produrre in blocco. Le altre
// condizioni seguono ElementFacts, anche quando mescolano più moduli.
type previewLoader struct {
	keys []string
	load func(context.Context, pgx.Tx, []string, map[string]Facts) error
}

func (s *Service) PreviewLoader(typ string, keys []string, fn func(context.Context, pgx.Tx, []string, map[string]Facts) error) {
	if s.preview == nil {
		s.preview = map[string]previewLoader{}
	}
	s.preview[typ] = previewLoader{keys, fn}
}

func (s *Service) PreviewElements(ctx context.Context, tx pgx.Tx, a Actor, typ string, keys []string) ([]*Element, map[string]Facts, error) {
	sc, err := s.scopeOf(ctx, tx, a)
	if err != nil {
		return nil, nil, err
	}
	sb := &sqlb{}
	where := visibleWhere(sb, "e", a, sc)
	where = append(where, "t.key="+sb.arg(typ), "e.number is not null", "coalesce(o.category,'') not in ('done','cancelled')", "(e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))")
	// Filtri di visibilità composti a runtime (sqlb) sul frammento condiviso selectElement: restano testuali.
	rows, err := tx.Query(ctx, selectElement+" where "+strings.Join(where, " and ")+" order by e.number desc,e.id limit 200", sb.args...)
	if err != nil {
		return nil, nil, err
	}
	els, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*Element, error) { return scanElement(row) })
	if err != nil {
		return nil, nil, err
	}
	loader := s.preview[typ]
	if loader.load == nil {
		return els, nil, nil
	}
	for _, k := range keys {
		if !slices.Contains(loader.keys, k) && !slices.Contains([]string{"type", "state", "category", "phase", "space"}, k) {
			return els, nil, nil
		}
	}
	out := map[string]Facts{}
	ids := make([]string, 0, len(els))
	for _, el := range els {
		f := Facts{}
		f.Set("type", el.TypeKey, el.TypeName)
		f.Set("state", el.State)
		f.Set("phase", el.State)
		f.Set("category", el.StateCategory)
		f.Set("space", el.SpaceKey)
		ids = append(ids, el.ID)
		out[el.ID] = f
	}
	if len(ids) > 0 {
		err = loader.load(ctx, tx, ids, out)
	}
	return els, out, err
}
