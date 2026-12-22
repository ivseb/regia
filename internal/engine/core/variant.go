package core

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// VariantChangedEvent: l'elemento è appena passato a un'altra variante di processo.
type VariantChangedEvent struct {
	Element *Element // l'elemento dopo lo spostamento
	Process string   // nome della nuova variante
	Rules   []Rule   // regole della nuova variante
	Actor   Actor
}

// VariantChangedFunc reagisce allo spostamento di variante nella stessa transazione.
type VariantChangedFunc func(ctx context.Context, tx pgx.Tx, ev VariantChangedEvent) error
