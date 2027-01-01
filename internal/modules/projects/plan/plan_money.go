package plan

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
)

// MoneyOfEach confronta, per ogni progetto, quanto costa il piano con il budget approvato. È l'unico posto che fa questi
// conti: li leggono il semaforo, la riga dei soldi, gli avvisi d'avvio e il fatto planned_cost.
func MoneyOfEach(ctx context.Context, tx pgx.Tx, projectIDs []string) (map[string]core.PlanMoney, error) {
	out := make(map[string]core.PlanMoney, len(projectIDs))
	if len(projectIDs) == 0 {
		return out, nil
	}
	rows, err := suppliersql.New(tx).PlanMoney(ctx, projectIDs)
	for _, r := range rows {
		out[r.ProjectID] = core.PlanMoney{CostCents: r.CostCents, Parts: int(r.Parts), MissingEstimates: int(r.Missing), ApprovedCents: r.ApprovedCents,
			Empty: r.Parts == 0 && !r.HasMilestones}
	}
	return out, err
}

// MoneyOf è MoneyOfEach per un progetto solo.
func MoneyOf(ctx context.Context, tx pgx.Tx, projectID string) (core.PlanMoney, error) {
	all, err := MoneyOfEach(ctx, tx, []string{projectID})
	return all[projectID], err
}

// ApprovedOfProject: il budget approvato del progetto e delle richieste da cui nasce (versioni correnti), anni promessi compresi.
func ApprovedOfProject(ctx context.Context, tx pgx.Tx, projectID string) (*int64, error) {
	m, err := MoneyOf(ctx, tx, projectID)
	return m.ApprovedCents, err
}

// BeforeRelease prepara ciò che legge chi sta per sbloccare i soldi del progetto: il piano accanto al budget, e se il progetto è
// già partito. Chi chiama ha già controllato che chi guarda veda gli importi.
func (s *Service) BeforeRelease(ctx context.Context, tx pgx.Tx, el *engine.Element) (*core.ReleaseCheck, error) {
	m, err := MoneyOf(ctx, tx, el.ID)
	if err != nil {
		return nil, err
	}
	out := &core.ReleaseCheck{NotStarted: el.StateCategory == "todo"}
	if m.Comparable() {
		out.Plan = &m
	}
	if el.ProcessVersionID == nil {
		return out, nil
	}
	// Con una fase di esecuzione nel processo conta quella: prima ci possono essere fasi in corso che non sono ancora il lavoro.
	fl, err := s.Eng.FlowOf(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	if before := engine.BeforeMeaning(fl.States, engine.MeaningExecution); before != nil {
		out.NotStarted = slices.Contains(before, el.State)
	}
	return out, nil
}
