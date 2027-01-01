package finance

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/modules/finance/internal/workmoney"
	"regia/internal/platform/sqlval"
)

// Un lavoro finito lascia all'area ciò che non ha speso né ordinato: il suo budget resta approvato, ma conta solo per quanto ha
// usato (budget_settle nel database, che rifà il conto se arriva ancora una fattura).
//
// Un lavoro annullato non tiene i soldi: il suo budget approvato diventa «released» e non conta più in nessuna somma
// (all'area resta impegnato solo ciò che è già ordinato o speso), quello in attesa di decisione si ritira. Se il lavoro
// riparte il budget torna approvato, ma solo se i soldi ci sono ancora: altrimenti se ne chiede uno nuovo.

// afterTransition libera i soldi di una richiesta o di un progetto che finisce o si annulla e li riprende se riparte.
func (s *Service) afterTransition(ctx context.Context, tx pgx.Tx, ev engine.TransitionEvent) error {
	if ev.Element.TypeKey != requestType && ev.Element.TypeKey != projectType {
		return nil
	}
	return WithFinance(ctx, tx, func() error {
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
			if err := s.workCancelled(ctx, tx, q, ev.Actor, ev.Element.ID); err != nil {
				return err
			}
			return s.settleWork(ctx, tx, ev.Actor, ev.Element.ID) // può essere l'ultimo pezzo aperto di un lavoro finito
		case cat.NowCategory == "done":
			return s.settleWork(ctx, tx, ev.Actor, ev.Element.ID)
		case closed(cat.FromCategory):
			lost, err := s.restoreWork(ctx, tx, ev.Actor, ev.Element.ID)
			if err != nil {
				return err
			}
			return workmoney.TellLost(ctx, tx, ev.Actor, ev.Element.ID, lost)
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
	left, err := q.MoneyLeftByClosing(ctx, budgetsql.MoneyLeftByClosingParams{ElementID: elementID, Cancelled: true})
	if err != nil {
		return err
	}
	if err := s.releaseBudgets(ctx, tx, a, []string{elementID}); err != nil {
		return err
	}
	return tellFreed(ctx, tx, a, elementID, left.Cents)
}

type closingKey struct{}

// Closing segna i passaggi di una chiusura che alla fine restituisce tutto insieme (ReturnUnused): dei soldi liberi si avvisa
// una volta sola, con il totale.
func (*Service) Closing(ctx context.Context) context.Context {
	return context.WithValue(ctx, closingKey{}, true)
}

func tellFreed(ctx context.Context, tx pgx.Tx, a engine.Actor, elementID string, cents int64) error {
	if ctx.Value(closingKey{}) != nil {
		return nil
	}
	return workmoney.TellFreed(ctx, tx, a, elementID, []string{elementID}, cents)
}

// settleWork chiude i conti del lavoro a cui appartiene l'elemento, se è finito: ciò che non ha usato torna all'area.
func (s *Service) settleWork(ctx context.Context, tx pgx.Tx, a engine.Actor, elementID string) error {
	rows, err := budgetsql.New(tx).SettleWork(ctx, elementID)
	if err != nil || len(rows) == 0 {
		return err
	}
	var freed int64
	for _, r := range rows {
		freed += r.ReturnedCents
		if err := audTyped(ctx, tx, a, "budget.settle", "budget", r.ID, struct {
			ReturnCents int64 `json:"return_cents"`
		}{r.ReturnedCents}); err != nil {
			return err
		}
		if err := s.syncPortfolio(ctx, tx, a, r.FiscalYearID); err != nil {
			return err
		}
	}
	if err := tellFreed(ctx, tx, a, elementID, freed); err != nil {
		return err
	}
	work, err := allocsql.New(tx).WorkElements(ctx, elementID)
	if err != nil {
		return err
	}
	return s.returnNodes(ctx, tx, a, work, "Il lavoro è finito", &ReturnResult{})
}

// restoreWork ridà al lavoro che riparte i soldi che aveva lasciato, e dice quanti non ci sono più.
func (s *Service) restoreWork(ctx context.Context, tx pgx.Tx, a engine.Actor, elementID string) (lost int64, err error) {
	q := budgetsql.New(tx)
	released, err := s.restoreBudgets(ctx, tx, q, a, elementID)
	if err != nil {
		return 0, err
	}
	settled, err := s.reopenSettled(ctx, tx, q, a, elementID)
	return released + settled, err
}

// reopenSettled ridà al lavoro che riparte i soldi che aveva lasciato, budget per budget, se ci sono ancora; altrimenti gli
// resta ciò che ha usato e il resto si chiede di nuovo.
func (s *Service) reopenSettled(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, a engine.Actor, elementID string) (lost int64, err error) {
	rows, err := q.SettledBudgets(ctx, elementID)
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if err := q.ReopenBudget(ctx, r.ID); err != nil {
			return 0, err
		}
		n, err := s.takeBack(ctx, tx, a, budgetsql.ReleasedBudgetsRow(r), (*budgetsql.Queries).TakeBackReturned)
		if err != nil {
			return 0, err
		}
		lost += n
	}
	return lost, nil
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
func (s *Service) restoreBudgets(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, a engine.Actor, elementID string) (lost int64, err error) {
	rows, err := q.ReleasedBudgets(ctx, elementID)
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		n, err := s.takeBack(ctx, tx, a, r, (*budgetsql.Queries).RestoreBudget)
		if err != nil {
			return 0, err
		}
		lost += n
	}
	return lost, nil
}

// takeBack ridà a un budget i soldi che aveva lasciato (take) se ci stanno ancora; altrimenti lo lascia com'è e dice quanto manca.
func (s *Service) takeBack(ctx context.Context, tx pgx.Tx, a engine.Actor, r budgetsql.ReleasedBudgetsRow, take func(*budgetsql.Queries, context.Context, string) error) (lost int64, err error) {
	try, err := tx.Begin(ctx)
	if err != nil {
		return 0, err
	}
	if err := take(budgetsql.New(try), ctx, r.ID); err != nil {
		return 0, err
	}
	if fits, err := s.stillFits(ctx, try, r, func(id, alloc string) error { return s.commitCheck(ctx, try, id, alloc) }); err != nil {
		return 0, err
	} else if !fits {
		return r.Cents, try.Rollback(ctx)
	}
	if err := try.Commit(ctx); err != nil {
		return 0, err
	}
	if err := s.aud(ctx, tx, a, "budget.restore", "budget", r.ID, nil); err != nil {
		return 0, err
	}
	return 0, s.syncPortfolio(ctx, tx, a, r.FiscalYearID)
}

// stillFits dice se un budget tornato libero trova ancora i suoi soldi: nell'area (inArea) e nell'anno.
func (s *Service) stillFits(ctx context.Context, tx pgx.Tx, r budgetsql.ReleasedBudgetsRow, inArea func(budgetID, allocID string) error) (bool, error) {
	if r.Kind == "forecast" {
		return true, nil
	}
	var err error
	if r.AllocationID != nil {
		err = inArea(r.ID, *r.AllocationID)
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

// wouldLose dice quanti soldi il lavoro non ritroverebbe ripartendo adesso, con i controlli di restoreWork ma senza scrivere.
func (s *Service) wouldLose(ctx context.Context, tx pgx.Tx, elementID string) (lost int64, err error) {
	q := budgetsql.New(tx)
	released, err := q.ReleasedBudgets(ctx, elementID)
	if err != nil {
		return 0, err
	}
	settled, err := q.SettledBudgets(ctx, elementID)
	if err != nil {
		return 0, err
	}
	back := map[string]int64{} // quanto ogni area ha già ridato ai budget precedenti
	check := func(r budgetsql.ReleasedBudgetsRow, returned int64) error {
		node := sqlval.Deref(r.AllocationID)
		fits, err := s.stillFits(ctx, tx, r, func(id, alloc string) error { return s.commitFits(ctx, tx, id, alloc, returned+back[node]) })
		if fits {
			back[node] += r.Cents
		} else {
			lost += r.Cents
		}
		return err
	}
	for _, r := range released {
		if err := check(r, 0); err != nil {
			return 0, err
		}
	}
	for _, r := range settled {
		if err := check(budgetsql.ReleasedBudgetsRow(r), r.Cents); err != nil {
			return 0, err
		}
	}
	return lost, nil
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
