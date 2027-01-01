package visibility

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/internal/visibilitysql"
)

// WithFullView esegue fn senza i filtri di chi guarda: riservatezza, perimetro delle unità e lavoro messo a fuoco. Serve agli
// effetti di una decisione, che toccano gli stessi elementi chiunque l'abbia presa: con la vista di una persona che legge
// solo la sua unità il resto sembrerebbe inesistente. Il tenant e chi agisce non cambiano. fn non restituisce dati a chi
// guarda. Se fn sbaglia la transazione si annulla, e con lei le impostazioni.
func WithFullView(ctx context.Context, tx pgx.Tx, fn func() error) error {
	q := visibilitysql.New(tx)
	before, err := q.CurrentView(ctx)
	if err != nil {
		return err
	}
	if err := q.SetView(ctx, visibilitysql.SetViewParams{}); err != nil {
		return err
	}
	if err := fn(); err != nil {
		return err
	}
	return q.SetView(ctx, visibilitysql.SetViewParams(before))
}
