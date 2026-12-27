package admin

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/rolesql"
	"regia/internal/platform/rbac"
)

// menuAreasPayload è il registro della scelta: areas nullo = si torna alla proposta di Regia.
type menuAreasPayload struct {
	Areas []string `json:"areas"`
}

// SetRoleMenuAreas sceglie le aree del menu di chi ha il ruolo, anche di sistema; nil torna alla proposta di Regia.
// Cambia solo che cosa si trova nel menu: ciò che la persona può aprire resta deciso dai permessi.
func (s *Service) SetRoleMenuAreas(ctx context.Context, a Actor, id string, areas []string) error {
	if !ValidID(id) {
		return ErrNotFound
	}
	for _, area := range areas {
		if !slices.Contains(rbac.MenuAreas, area) {
			return invalid("areas", "area del menu sconosciuta: "+area)
		}
	}
	return s.tx(ctx, a, func(tx pgx.Tx) error {
		n, err := rolesql.New(tx).SetRoleMenuAreas(ctx, rolesql.SetRoleMenuAreasParams{ID: id, Areas: areas})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrNotFound
		}
		return a.audit(ctx, tx, "role.menu_areas", "role", id, menuAreasPayload{Areas: areas})
	})
}
