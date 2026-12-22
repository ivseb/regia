package change

import (
	"context"
	"math"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/projectsql"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/audit"
)

// ToleranceInput imposta le tolleranze del progetto: un valore nullo torna a quella del tenant.
type ToleranceInput struct {
	Days      *int     `json:"days"`
	BudgetPct *float64 `json:"budget_pct"`
}

// SetTolerance salva le tolleranze del progetto e ricontrolla il piano: con tolleranze più strette
// la change request può nascere subito.
func (s *Service) SetTolerance(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string, in ToleranceInput) (*core.Plan, error) {
	proj, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if ok, err := plan.CanEditTolerance(ctx, tx, actor, proj.ID); err != nil || !ok {
		return nil, core.FirstErr(err, engine.ErrForbidden)
	}
	if in.Days != nil && (*in.Days < 0 || *in.Days > 365) {
		return nil, engine.InvalidCode("validation.projects.tolerance_days", "days", "la tolleranza va da 0 a 365 giorni lavorativi")
	}
	if in.BudgetPct != nil && (math.IsNaN(*in.BudgetPct) || *in.BudgetPct < 0 || *in.BudgetPct > 100) {
		return nil, engine.InvalidCode("validation.projects.tolerance_budget", "budget_pct", "la tolleranza sul budget va da 0 a 100%%")
	}
	q := projectsql.New(tx)
	params := projectsql.SetToleranceParams{ElementID: proj.ID, ToleranceBudgetPct: in.BudgetPct}
	if in.Days != nil {
		params.ToleranceDays = new(int32(*in.Days))
	}
	count, err := q.SetTolerance(ctx, params)
	if err != nil {
		return nil, err
	}
	if count == 0 {
		if err := q.InitTolerance(ctx, projectsql.InitToleranceParams(params)); err != nil {
			return nil, err
		}
	}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "plan", "tolerance", in, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.tolerance", EntityType: core.TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, in); err != nil {
		return nil, err
	}
	if err := s.CheckTolerances(ctx, tx, actor, proj.ID); err != nil {
		return nil, err
	}
	return s.GetPlan(ctx, tx, actor, proj.ID)
}
