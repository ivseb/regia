package admin

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/platform/admin/internal/rolesql"
)

// RoleReach dice a chi arriva un ruolo: serve prima di eliminarlo.
type RoleReach struct {
	// People sono le persone che oggi hanno il ruolo, per qualunque strada.
	People int `json:"people"`
	// Units sono le unità che lo danno a chi ne fa parte.
	Units []string `json:"units"`
}

// RoleReach conta chi perderebbe il ruolo se si eliminasse.
func (s *Service) RoleReach(ctx context.Context, tenantID, id string) (*RoleReach, error) {
	if !ValidID(id) {
		return nil, ErrNotFound
	}
	out := &RoleReach{Units: []string{}}
	err := s.read(ctx, tenantID, func(tx pgx.Tx) error {
		q := rolesql.New(tx)
		if _, err := q.RoleForDelete(ctx, id); err != nil {
			return notFound(err)
		}
		people, err := q.RolePeople(ctx, id)
		if err != nil {
			return err
		}
		out.People = int(people)
		units, err := q.RoleUnits(ctx, id)
		out.Units = append(out.Units, units...)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
