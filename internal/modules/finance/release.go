package finance

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/budgetsql"
)

// Un lavoro annullato non tiene i soldi: il suo budget approvato diventa «released» e non conta più in nessuna somma
// (all'area resta impegnato solo ciò che è già ordinato o speso), quello in attesa di decisione si ritira. Se il lavoro
// riparte il budget torna approvato, ma solo se i soldi ci sono ancora: altrimenti se ne chiede uno nuovo.

// afterTransition libera i soldi di una richiesta o di un progetto che si annulla e li riprende se riparte.
func (s *Service) afterTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != requestType && ev.Element.TypeKey != projectType {
		return nil
	}
	return withFinance(ctx, tx, func() error {
		q := budgetsql.New(tx)
		cat, err := q.PhaseCategories(ctx, budgetsql.PhaseCategoriesParams{ElementID: ev.Element.ID, FromPhase: ev.From})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil
			}
			return err
		}
		closed := func(c string) bool { return c == "cancelled" || c == "done" }
		switch {
		case cat.NowCategory == "cancelled":
			return s.workCancelled(ctx, tx, q, ev.Actor, ev.Element.ID)
		case closed(cat.FromCategory) && !closed(cat.NowCategory):
			return s.restoreBudgets(ctx, tx, q, ev.Actor, ev.Element.ID)
		}
		return nil
	})
}

func (s *Service) workCancelled(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, a engine.Actor, elementID string) error {
	open, err := q.SubmittedRequests(ctx, elementID)
	if err != nil {
		return err
	}
	for _, id := range open {
		if err := s.ap.WithdrawWithElement(ctx, tx, a, id, "Il lavoro è stato annullato"); err != nil {
			return err
		}
	}
	return s.releaseBudgets(ctx, tx, a, []string{elementID})
}

// releaseBudgets toglie dalle somme i budget approvati degli elementi indicati, tranne quelli di un anno o di un periodo chiuso.
func (s *Service) releaseBudgets(ctx context.Context, tx pgx.Tx, a engine.Actor, elementIDs []string) error {
	rows, err := budgetsql.New(tx).ReleaseBudgets(ctx, elementIDs)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := s.aud(ctx, tx, a, "budget.release", "budget", r.ID, nil); err != nil {
			return err
		}
		if err := s.syncPortfolio(ctx, tx, a, r.FiscalYearID); err != nil {
			return err
		}
	}
	return nil
}

// restoreBudgets rimette in vigore i budget del lavoro che riparte, se stanno ancora nell'area e nell'esercizio.
func (s *Service) restoreBudgets(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, a engine.Actor, elementID string) error {
	rows, err := q.ReleasedBudgets(ctx, elementID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		fits, err := s.stillFits(ctx, tx, r)
		if err != nil {
			return err
		}
		if !fits {
			continue
		}
		if err := q.RestoreBudget(ctx, r.ID); err != nil {
			return err
		}
		if err := s.aud(ctx, tx, a, "budget.restore", "budget", r.ID, nil); err != nil {
			return err
		}
		if err := s.syncPortfolio(ctx, tx, a, r.FiscalYearID); err != nil {
			return err
		}
	}
	return nil
}

// stillFits dice se un budget tornato libero trova ancora i suoi soldi.
func (s *Service) stillFits(ctx context.Context, tx pgx.Tx, r budgetsql.ReleasedBudgetsRow) (bool, error) {
	if r.Kind == "forecast" {
		return true, nil
	}
	var err error
	if r.AllocationID != nil {
		err = s.commitCheck(ctx, tx, r.ID, *r.AllocationID)
	}
	if err == nil {
		err = s.ceilingCheck(ctx, tx, r.ID)
	}
	var full *engine.ValidationError
	if errors.As(err, &full) {
		return false, nil
	}
	return err == nil, err
}

// areaReturnLines aggiunge all'anteprima i soldi che tornano liberi nelle aree che pagano direttamente i lavori.
func (s *Service) areaReturnLines(ctx context.Context, tx pgx.Tx, elementIDs []string, pv *ReturnPreview) error {
	rows, err := budgetsql.New(tx).AreaBudgetsOf(ctx, elementIDs)
	if err != nil {
		return err
	}
	var p *Period
	var byID map[string]*Node
	for _, r := range rows {
		if p == nil || p.ID != r.PeriodID {
			if p, err = s.period(ctx, tx, r.PeriodID); err != nil {
				return err
			}
			if byID, err = s.numberedNodes(ctx, tx, p); err != nil {
				return err
			}
		}
		n := byID[r.AllocationID]
		if n == nil {
			continue
		}
		w := n.work(r.Work)
		// Se il lavoro va avanti con un altro budget sulla stessa area, le spese pesano prima su quello.
		used := max(w.spent+w.orders-(w.share-r.Cents), 0)
		pv.Lines = append(pv.Lines, ReturnLine{AllocationID: n.ID, ElementKey: r.ElementKey, Label: r.ElementKey, PeriodID: p.ID, Period: p.Name,
			FiscalYear: p.FiscalYear, ParentID: n.ID, ParentLabel: n.Label, AllocatedCents: r.Cents, UsedCents: used,
			ReturnCents: max(r.Cents-used, 0), OverCents: max(used-r.Cents, 0)})
		pv.TotalCents += max(r.Cents-used, 0)
	}
	return nil
}

// numberedNodes legge i nodi di un periodo con i loro numeri, per id.
func (s *Service) numberedNodes(ctx context.Context, tx pgx.Tx, p *Period) (map[string]*Node, error) {
	nodes, err := s.loadNodes(ctx, tx, p.ID)
	if err != nil {
		return nil, err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return nil, err
	}
	byID := make(map[string]*Node, len(nodes))
	for _, n := range nodes {
		byID[n.ID] = n
	}
	return byID, nil
}
