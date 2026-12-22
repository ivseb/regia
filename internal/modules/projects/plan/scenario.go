package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
)

// ApplyScenario viene eseguito nella transazione del chiamante. Il blocco
// serializza le conferme concorrenti. Qualunque errore annulla tutte le voci.
func (s *Service) ApplyScenario(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in core.ScenarioInput, expected string) (*core.Scenario, error) {
	project, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if err = projectsql.New(tx).LockProject(ctx, project.ID); err != nil {
		return nil, err
	}
	p, err := s.GetPlan(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	preview, err := p.Preview(in)
	if err != nil {
		return nil, err
	}
	if preview.Fingerprint != expected {
		return nil, engine.InvalidValue("preview", "il piano è cambiato, ricalcola l’anteprima")
	}
	if in.Move != "" {
		line := preview.Lines[0]
		changes, err := s.Schedule(ctx, tx, actor, in.Move, line.Start, line.End, true)
		if err != nil {
			return nil, err
		}
		// Schedule rilegge le dipendenze. Annulla la transazione anche se nel
		// frattempo è cambiato un elemento interessato dalla cascata.
		if len(changes) != len(preview.Lines) {
			return nil, engine.InvalidValue("preview", "il piano è cambiato, ricalcola l’anteprima")
		}
		for i, c := range changes {
			l := preview.Lines[i]
			if c.ID != l.ID || c.Start != l.Start || c.End != l.End {
				return nil, engine.InvalidValue("preview", "il piano è cambiato, ricalcola l’anteprima")
			}
		}
		return preview, nil
	}
	var ids []string
	for n, line := range preview.Lines {
		step := in.Steps[n]
		item := ItemInput{Kind: line.Kind, Title: line.Title, ParentID: in.Parent, PhaseID: in.Phase, Start: line.Start, End: line.End}
		if line.Kind == core.TypeWorkPackage {
			mode := core.ModeWaterfall
			item.Mode = &mode
		}
		if step.Milestone {
			item.Date = line.Start
		} else {
			effort := float64(step.Effort)
			item.EffortDays = &effort
		}
		if step.After > 0 {
			item.DependsOn = []DepInput{{Ref: ids[step.After-1], Kind: "fs"}}
		}
		created, err := s.CreateItem(ctx, tx, actor, project.ID, item)
		if err != nil {
			return nil, err
		}
		ids = append(ids, created.ID)
	}
	return preview, nil
}
