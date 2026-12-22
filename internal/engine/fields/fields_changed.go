package fields

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine/core"
)

// OnFieldsChanged registra una reazione eseguita dopo ogni modifica che cambia almeno un campo,
// dopo le regole «change:<campo>» del processo.
func (s *Service) OnFieldsChanged(fn core.FieldsChangedFunc) {
	s.Hooks.FieldsChanged = append(s.Hooks.FieldsChanged, fn)
}

// FieldsChanged avvisa le reazioni registrate che dei campi sono cambiati; senza campi cambiati non fa nulla.
func (s *Service) FieldsChanged(ctx context.Context, tx pgx.Tx, ev core.FieldsChangedEvent) error {
	if len(ev.Changed) == 0 {
		return nil
	}
	ev.Origin = OriginOf(ctx)
	for _, fn := range s.Hooks.FieldsChanged {
		if err := fn(ctx, tx, ev); err != nil {
			return err
		}
	}
	return nil
}
