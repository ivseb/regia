package catalog

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/grc/core"
	"regia/internal/modules/grc/internal/grcsql"
	"regia/internal/platform/sqlval"
)

// Pubblicazione di una versione del catalogo: la versione corrente viene superata e ciò che il
// tenant ha costruito sui requisiti passa alla nuova.

func (s *Service) publishVersion(ctx context.Context, tx pgx.Tx, actor engine.Actor, fwID, versionID string) error {
	q := grcsql.New(tx)
	n, err := q.CountAssessableRequirements(ctx, versionID)
	if err != nil {
		return err
	}
	if n == 0 {
		return engine.InvalidCode("validation.grc.catalog_no_requirements", "items", "il catalogo non ha requisiti da valutare: aggiungili prima di pubblicare")
	}
	oldID, err := q.PublishedVersionID(ctx, fwID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if oldID != "" {
		if err := q.SupersedeVersion(ctx, oldID); err != nil {
			return err
		}
	}
	if err := q.PublishVersion(ctx, grcsql.PublishVersionParams{ID: versionID, PublishedBy: sqlval.OptionalString(actor.MemberID)}); err != nil {
		return err
	}
	carried := map[string]int64{}
	if oldID != "" {
		if carried, err = carryOver(ctx, q, oldID, versionID); err != nil {
			return err
		}
	}
	if err := core.Audited(ctx, tx, actor, "grc.catalog.publish", "framework", fwID, map[string]any{
		"version_id": versionID, "previous": oldID, "carried": carried}); err != nil {
		return err
	}
	_, err = s.Recompute(ctx, tx, actor)
	return err
}

// carryOver porta sulla nuova versione ciò che il tenant ha costruito sui requisiti, per
// riferimento, e ritira l'abilitazione della versione superata.
func carryOver(ctx context.Context, q *grcsql.Queries, oldID, versionID string) (map[string]int64, error) {
	carried := map[string]int64{}
	steps := []struct {
		name string
		run  func() (int64, error)
	}{
		{"controls", func() (int64, error) {
			return q.CarryControlRequirements(ctx, grcsql.CarryControlRequirementsParams{OldVersion: oldID, NewVersion: versionID})
		}},
		{"applicability", func() (int64, error) {
			return q.CarryApplicability(ctx, grcsql.CarryApplicabilityParams{OldVersion: oldID, NewVersion: versionID})
		}},
		{"mappings_from", func() (int64, error) {
			return q.CarryMappingsFrom(ctx, grcsql.CarryMappingsFromParams{OldVersion: oldID, NewVersion: versionID})
		}},
		{"mappings_to", func() (int64, error) {
			return q.CarryMappingsTo(ctx, grcsql.CarryMappingsToParams{OldVersion: oldID, NewVersion: versionID})
		}},
	}
	for _, st := range steps {
		n, err := st.run()
		if err != nil {
			return nil, fmt.Errorf("passaggio di %s alla nuova versione: %w", st.name, err)
		}
		carried[st.name] = n
	}
	if err := q.DeleteVersionApplicability(ctx, oldID); err != nil {
		return nil, err
	}
	if err := q.CarryTenantFramework(ctx, grcsql.CarryTenantFrameworkParams{OldVersion: &oldID, NewVersion: &versionID}); err != nil {
		return nil, err
	}
	if err := q.RetireTenantFramework(ctx, oldID); err != nil {
		return nil, err
	}
	return carried, nil
}
