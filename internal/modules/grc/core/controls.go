package core

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// ControlRef trova l'id di un controllo per chiave (GRC-3) o id.
func (s *Service) ControlRef(ctx context.Context, tx pgx.Tx, ref string) (string, error) {
	el, err := s.Eng.Get(ctx, tx, SysActor, ref)
	if err != nil {
		return "", err
	}
	if el.TypeKey != ControlType {
		return "", engine.ErrNotFound
	}
	return el.ID, nil
}
