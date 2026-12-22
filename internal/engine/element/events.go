package element

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// On registra la reazione di un modulo a un evento di un altro modulo, senza che si importino.
// La reazione gira nella transazione di chi emette l'evento.
func (s *Service) On(event string, fn func(ctx context.Context, tx pgx.Tx, id string) error) {
	if s.Events == nil {
		s.Events = map[string][]func(ctx context.Context, tx pgx.Tx, id string) error{}
	}
	s.Events[event] = append(s.Events[event], fn)
}

// Emit esegue le reazioni registrate per l'evento; la prima che fallisce interrompe e annulla.
func (s *Service) Emit(ctx context.Context, tx pgx.Tx, event, id string) error {
	for _, fn := range s.Events[event] {
		if err := fn(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}
