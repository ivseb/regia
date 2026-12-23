package plan

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/itemssql"
)

// Today è oggi in UTC, a mezzanotte.
func Today() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }

// GetPlan restituisce il piano del progetto.
func (s *Service) GetPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*core.Plan, error) {
	el, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	p, err := s.LoadPlan(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	if err := s.OpenGateBody(ctx, tx, actor, el, p); err != nil {
		return nil, err
	}
	if err := s.LimitPlan(ctx, tx, actor, p, nil); err != nil {
		return nil, err
	}
	if p.CanEdit, err = core.CanPlan(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	if p.CanAskChange = p.CanEdit; !p.CanAskChange {
		if p.CanAskChange, err = FollowsAPart(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
	}
	if p.CanEditTolerance, err = CanEditTolerance(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	return p, nil
}

// LoadPlanByItem carica il piano del progetto di una voce (nil se non è una voce di piano).
func (s *Service) LoadPlanByItem(ctx context.Context, tx pgx.Tx, itemID string) (*core.Plan, error) {
	projectID, err := itemssql.New(tx).PlanByItem(ctx, &itemID)
	if errors.Is(err, pgx.ErrNoRows) || projectID == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	el, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, projectID)
	if err != nil {
		return nil, err
	}
	return s.LoadPlan(ctx, tx, el)
}

// Round1 arrotonda a una cifra decimale.
func Round1(v float64) float64 { return math.Round(v*10) / 10 }
