package plan

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// BaselineBudget è il passaggio dei soldi della baseline da un importo approvato a quello nuovo, nella storia e nel registro.
type BaselineBudget struct {
	BaselineID string `json:"baseline_id"`
	Number     int32  `json:"number"`
	FromCents  int64  `json:"from_cents"`
	ToCents    int64  `json:"to_cents"`
}

// BaselineRebased è ciò che resta nella storia del progetto.
type BaselineRebased struct {
	Number int32 `json:"number"`
}

// RebaseBudget porta nella baseline il budget approvato adesso: stesse voci e stesse date, soldi nuovi. Chi ha firmato il budget ha
// già detto sì, quindi non serve una variazione; la baseline di prima resta nella storia. Senza baseline, o se non aveva soldi
// approvati, o se sono gli stessi, non fa niente.
func (s *Service) RebaseBudget(ctx context.Context, tx pgx.Tx, actor engine.Actor, p *core.Plan) error {
	if p.Baseline == nil || p.Baseline.Budget == nil || p.Baseline.Budget.ApprovedCents == nil {
		return nil
	}
	cur, err := s.BudgetSnapshot(ctx, tx, p)
	if err != nil || cur == nil || cur.ApprovedCents == nil || cur.Currency != p.Baseline.Budget.Currency {
		return err
	}
	from, to := *p.Baseline.Budget.ApprovedCents, *cur.ApprovedCents
	if from == to {
		return nil
	}
	q := changesql.New(tx)
	row, err := q.CopyBaseline(ctx, changesql.CopyBaselineParams{BaselineID: p.Baseline.ID, ApprovedCents: to, CreatedBy: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return err
	}
	if err := q.CopyBaselineItems(ctx, changesql.CopyBaselineItemsParams{NewID: row.ID, BaselineID: p.Baseline.ID}); err != nil {
		return err
	}
	// La storia la legge chiunque segua il progetto: gli importi stanno solo nel registro.
	if err := engine.AddActivity(ctx, tx, p.Project.ID, actor.MemberID, "plan", "baseline_budget", BaselineRebased{Number: row.Number}, nil); err != nil {
		return err
	}
	done := BaselineBudget{BaselineID: row.ID, Number: row.Number, FromCents: from, ToCents: to}
	return audit.AppendPayload(ctx, tx, audit.Event{Action: "plan.baseline.budget", EntityType: core.TypeProject, EntityID: p.Project.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, done)
}
