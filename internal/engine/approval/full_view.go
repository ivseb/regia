package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// WithFullView esegue fn senza i filtri di chi guarda: riservatezza, perimetro delle unità e lavoro messo a fuoco. Serve agli
// effetti di una decisione, che toccano gli stessi elementi chiunque l'abbia presa: con la vista di una persona che legge
// solo la sua unità il resto sembrerebbe inesistente. Il tenant e chi agisce non cambiano. fn non restituisce dati a chi
// guarda. Se fn sbaglia la transazione si annulla, e con lei le impostazioni.
func WithFullView(ctx context.Context, tx pgx.Tx, fn func() error) error {
	var viewer, focus string
	if err := tx.QueryRow(ctx, `select coalesce(current_setting('app.viewer', true), ''), coalesce(current_setting('app.scope_focus', true), '')`).
		Scan(&viewer, &focus); err != nil {
		return err
	}
	if err := setView(ctx, tx, "", ""); err != nil {
		return err
	}
	if err := fn(); err != nil {
		return err
	}
	return setView(ctx, tx, viewer, focus)
}

func setView(ctx context.Context, tx pgx.Tx, viewer, focus string) error {
	_, err := tx.Exec(ctx, `select set_config('app.viewer', $1, true), set_config('app.scope_focus', $2, true)`, viewer, focus)
	return err
}
