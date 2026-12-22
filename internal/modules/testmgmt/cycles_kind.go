package testmgmt

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/testmgmt/internal/testsql"
	"regia/internal/platform/sqlval"
)

// applyKindProject imposta tipo, progetto e criteri di uscita. Con l'accettazione richiesta o firmata
// tipo e progetto non si cambiano: la firma riguarda quel ciclo di quel progetto.
func (s *Service) applyKindProject(ctx context.Context, tx pgx.Tx, actor engine.Actor, id string, in CycleInput) error {
	if in.Kind == nil && in.Project == nil && in.ExitCriteria == nil {
		return nil
	}
	q := testsql.New(tx)
	scope, err := q.CycleKindScope(ctx, id)
	if err != nil {
		return err
	}
	kind, proj, locked := scope.CycleKind, scope.ProjectElementID, scope.Locked

	if in.Kind != nil {
		if err := setCycleKind(ctx, q, id, *in.Kind, kind, locked); err != nil {
			return err
		}
	}
	if in.Project != nil {
		if err := s.setCycleProject(ctx, tx, q, actor, id, *in.Project, proj, locked); err != nil {
			return err
		}
	}
	if in.ExitCriteria != nil {
		if err := in.ExitCriteria.validate(); err != nil {
			return err
		}
		raw, _ := json.Marshal(in.ExitCriteria)
		if string(raw) == "{}" {
			raw = nil
		}
		if err := q.SetCycleExitCriteria(ctx, testsql.SetCycleExitCriteriaParams{ID: id, Criteria: raw}); err != nil {
			return err
		}
	}
	return nil
}

// setCycleKind imposta il tipo del ciclo, che con l'accettazione già chiesta o firmata non cambia.
func setCycleKind(ctx context.Context, q *testsql.Queries, id, raw string, current *string, locked bool) error {
	k := strings.TrimSpace(raw)
	if k != "" && !validKind(k) {
		return engine.InvalidCode("validation.testing.cycle_kind", "kind", "tipo di ciclo non valido")
	}
	if locked && k != sqlval.Deref(current) {
		return engine.InvalidCode("validation.testing.acceptance_locked", "kind", "l'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano")
	}
	return q.SetCycleKind(ctx, testsql.SetCycleKindParams{ID: id, Kind: sqlval.OptionalString(k)})
}

// setCycleProject imposta il progetto del ciclo («» lo toglie), che con l'accettazione già chiesta o firmata non cambia.
func (s *Service) setCycleProject(ctx context.Context, tx pgx.Tx, q *testsql.Queries, actor engine.Actor, id, raw string, current *string, locked bool) error {
	var pid *string
	if ref := strings.TrimSpace(raw); ref != "" {
		el, err := s.eng.Get(ctx, tx, actor, ref)
		if err != nil {
			return engine.NotFound("project", "", "progetto inesistente")
		}
		if el.TypeKey != "project" {
			return engine.InvalidCode("validation.testing.project_type", "project", "l'elemento indicato non è un progetto")
		}
		pid = &el.ID
		if locked && el.ID != sqlval.Deref(current) {
			return engine.InvalidCode("validation.testing.acceptance_locked", "project", "l'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano")
		}
	} else if locked {
		return engine.InvalidCode("validation.testing.acceptance_locked", "project", "l'accettazione è già stata chiesta o firmata: il tipo e il progetto del ciclo non si cambiano")
	}
	return q.SetCycleProject(ctx, testsql.SetCycleProjectParams{ID: id, ProjectID: pid})
}
