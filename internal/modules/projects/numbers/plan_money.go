package numbers

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/plan"
)

// attachPlanMoney confronta il costo del piano con il budget approvato, per i progetti ancora aperti di cui chi guarda vede
// gli importi. Non dipende dalla fase: le fasi le decide l'organizzazione, i soldi devono bastare in tutte.
func (s *Service) attachPlanMoney(ctx context.Context, tx pgx.Tx, actor engine.Actor, plans []*core.Plan, out map[string]*Numbers) error {
	var open []string
	for _, p := range plans {
		if cat := p.Project.StateCategory; cat != "done" && cat != "cancelled" {
			open = append(open, p.Project.ID)
		}
	}
	if len(open) == 0 {
		return nil
	}
	visible, err := s.BudgetVisibleAmong(ctx, tx, actor, open)
	if err != nil {
		return err
	}
	money, err := plan.MoneyOfEach(ctx, tx, visible)
	if err != nil {
		return err
	}
	for id, m := range money {
		if m.Comparable() {
			out[id].PlanMoney = &m
		}
	}
	return nil
}

// notePlanMoney: un piano che costa più dei soldi che ha non è in regola, anche se le date tornano.
func (n *Numbers) notePlanMoney() {
	if n.PlanMoney == nil || n.PlanMoney.OverCents() == 0 {
		return
	}
	n.Reasons = append(n.Reasons, "plan_over_budget")
	if n.Signal == "green" {
		n.Signal = "amber"
	}
}
