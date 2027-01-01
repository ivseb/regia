package change

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/changesql"
)

// hideRestrictedDeviations completa gli scostamenti con chiave e titolo e nasconde il titolo delle voci che chi legge non può vedere.
func hideRestrictedDeviations(ctx context.Context, tx pgx.Tx, r *core.Reader, c *ChangeRequest, items map[string]changesql.DeviationItemsRow) error {
	for i := range c.Deviations {
		d := &c.Deviations[i]
		item := items[d.ItemID]
		d.Key, d.Title = item.Ref, item.Title
		if d.Kind == core.TypeMilestone || d.Kind == DevScopeAdded || d.Kind == DevScopeRemoved {
			if ok, err := r.Can(ctx, tx, d.ItemID); err != nil {
				return err
			} else if !ok {
				d.Restricted, d.Title = true, ""
			}
		}
	}
	return nil
}

// dropBudgetData toglie da una richiesta di variazione i numeri di budget e gli scostamenti di budget, per chi non può vederli.
func dropBudgetData(c *ChangeRequest) {
	c.BudgetPct, c.ProposedBudgetCents, c.CurrentBudgetCents = nil, nil, nil
	devs := c.Deviations[:0]
	for _, d := range c.Deviations {
		if d.Kind != DevBudget {
			devs = append(devs, d)
		}
	}
	c.Deviations = devs
}

func (s *Service) changeRequests(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, only string) ([]ChangeRequest, error) {
	q := changesql.New(tx)
	rows, err := q.ListChanges(ctx, changesql.ListChangesParams{ProjectID: proj.ID, OnlyID: only})
	if err != nil {
		return nil, err
	}
	out := make([]ChangeRequest, len(rows))
	for i, row := range rows {
		out[i], err = ChangeFromRow(row)
		if err != nil {
			return nil, err
		}
	}
	// Titoli e chiavi degli scostamenti dal piano, con i limiti di visibilità dell'attore.
	r := s.Reader(actor)
	items := map[string]changesql.DeviationItemsRow{}
	if len(out) > 0 {
		refs, err := q.DeviationItems(ctx, proj.ID)
		if err != nil {
			return nil, err
		}
		for _, ref := range refs {
			items[ref.ID] = ref
		}
	}
	budgetOK, err := s.BudgetVisible(ctx, tx, actor, proj)
	if err != nil {
		return nil, err
	}
	canPlanIt, err := core.CanPlan(ctx, tx, actor, proj.ID)
	if err != nil {
		return nil, err
	}
	kept := out[:0]
	for _, c := range out {
		ok, err := r.Can(ctx, tx, c.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		if err := hideRestrictedDeviations(ctx, tx, r, &c, items); err != nil {
			return nil, err
		}
		c.CanSubmit = canPlanIt && c.Status == "draft"
		c.CanWithdraw = canPlanIt && (c.Status == "draft" || c.Status == "pending")
		if !budgetOK {
			dropBudgetData(&c)
		}
		kept = append(kept, c)
	}
	return kept, nil
}
