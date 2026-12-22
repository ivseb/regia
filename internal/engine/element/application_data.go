package element

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
)

// OnApplicationChanged registra una reazione alla modifica dei dati di un'applicazione.
func (s *Service) OnApplicationChanged(fn core.ApplicationChangedFunc) {
	s.Hooks.ApplicationChanged = append(s.Hooks.ApplicationChanged, fn)
}

// ApplicationChanged avvisa i moduli registrati (nessuno se non è cambiato niente).
func (s *Service) ApplicationChanged(ctx context.Context, tx pgx.Tx, ev core.ApplicationChangedEvent) error {
	if len(ev.Changed) == 0 {
		return nil
	}
	for _, fn := range s.Hooks.ApplicationChanged {
		if err := fn(ctx, tx, ev); err != nil {
			return err
		}
	}
	return nil
}
