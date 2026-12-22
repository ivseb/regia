package element

import (
	"context"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
	"regia/internal/engine/visibility"
)

// PreviewLoader registra come un modulo calcola in blocco, per un tipo, i fatti elencati in keys. Chi chiama PreviewElements con altre chiavi non ottiene fatti.
func (s *Service) PreviewLoader(typ string, keys []string, fn func(context.Context, pgx.Tx, []string, map[string]core.Facts) error) {
	if s.Preview == nil {
		s.Preview = map[string]core.PreviewLoader{}
	}
	s.Preview[typ] = core.PreviewLoader{Keys: keys, Load: fn}
}

// PreviewElements dà fino a 200 elementi aperti e numerati di un tipo, visibili all'attore e non riservati ad altri, con i fatti calcolati dal caricatore del tipo. I fatti sono nil se il tipo non ha un caricatore o se keys contiene chiavi che non sa produrre. Serve a mostrare l'effetto di una condizione prima di salvarla.
func (s *Service) PreviewElements(ctx context.Context, tx pgx.Tx, a core.Actor, typ string, keys []string) ([]*core.Element, map[string]core.Facts, error) {
	sc, err := s.ScopeOf(ctx, tx, a)
	if err != nil {
		return nil, nil, err
	}
	sb := &Sqlb{}
	where := VisibleWhere(sb, "e", a, sc)
	where = append(where, "t.key="+sb.Arg(typ), "e.number is not null", "coalesce(o.category,'') not in ('done','cancelled')", "(e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))")
	// Filtri di visibilità composti a runtime (sqlb) sul frammento condiviso selectElement: restano testuali.
	rows, err := tx.Query(ctx, visibility.SelectElement+" where "+strings.Join(where, " and ")+" order by e.number desc,e.id limit 200", sb.Args...)
	if err != nil {
		return nil, nil, err
	}
	els, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (*core.Element, error) { return visibility.ScanElement(row) })
	if err != nil {
		return nil, nil, err
	}
	loader := s.Preview[typ]
	if loader.Load == nil {
		return els, nil, nil
	}
	for _, k := range keys {
		if !slices.Contains(loader.Keys, k) && !slices.Contains([]string{"type", "state", "category", "phase", "space"}, k) {
			return els, nil, nil
		}
	}
	out := map[string]core.Facts{}
	ids := make([]string, 0, len(els))
	for _, el := range els {
		f := core.Facts{}
		f.Set("type", el.TypeKey, el.TypeName)
		f.Set("state", el.State)
		f.Set("phase", el.State)
		f.Set("category", el.StateCategory)
		f.Set("space", el.SpaceKey)
		ids = append(ids, el.ID)
		out[el.ID] = f
	}
	if len(ids) > 0 {
		err = loader.Load(ctx, tx, ids, out)
	}
	return els, out, err
}
