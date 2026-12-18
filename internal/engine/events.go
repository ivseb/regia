package engine

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// On registra la reazione di un modulo a un evento di un altro modulo, senza che si importino.
// La reazione gira nella transazione di chi emette l'evento.
func (s *Service) On(event string, fn func(ctx context.Context, tx pgx.Tx, id string) error) {
	if s.events == nil {
		s.events = map[string][]func(ctx context.Context, tx pgx.Tx, id string) error{}
	}
	s.events[event] = append(s.events[event], fn)
}

// Emit esegue le reazioni registrate per l'evento; la prima che fallisce interrompe e annulla.
func (s *Service) Emit(ctx context.Context, tx pgx.Tx, event, id string) error {
	for _, fn := range s.events[event] {
		if err := fn(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}
