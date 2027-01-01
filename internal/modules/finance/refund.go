package finance

import (
	"cmp"
	"context"
	"encoding/json"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/modules/finance/internal/returnplan"
	"regia/internal/modules/finance/internal/workmoney"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Restituzione del budget non impegnato di un progetto o di una richiesta che si chiude («Chiudi e restituisci», ritorno alla
// richiesta, lavoro finito).
//
// Per ogni nodo «element» dell'elemento, in un periodo non chiuso, la parte che non serve più torna al padre con un movimento
// «return», tutti nello stesso batch. Conta ciò che è speso o ordinato, non il budget approvato: quello è il piano che si
// abbandona. Per questo «Chiudi e restituisci» scollega i budget: non impegnano più un nodo che si è ristretto.
//
//	restituibile = stanziato - ripartito ai figli - (ordini da fatturare + consuntivo)
//
// Se invece i soldi vengono direttamente da un'area non c'è niente da spostare: il budget del lavoro torna libero
// (release.go) e all'area resta impegnato solo ciò che è già ordinato o speso.
//
// L'anteprima e la conferma girano con il permesso della finanza (WithFinance): chi chiude un progetto
// non vede l'albero sopra il suo nodo. Chi può chiamarle lo decide il chiamante (modulo ritorno).

// I tipi della restituzione stanno in returnplan, con il raggruppamento per chi riceve.
type (
	ReturnLine          = returnplan.ReturnLine
	ReturnPreview       = returnplan.ReturnPreview
	ReturnResult        = returnplan.ReturnResult
	ProjectReturnRecord = returnplan.ProjectReturnRecord
)

// planReturn calcola le righe; con lock blocca prima i periodi coinvolti (in ordine, per non incrociare le attese).
func (s *Service) planReturn(ctx context.Context, tx pgx.Tx, elementIDs []string, lock bool) (*ReturnPreview, map[string]string, error) {
	pv := &ReturnPreview{Lines: []ReturnLine{}, ByTarget: []returnplan.ReturnTarget{}, SkippedPeriods: []returnplan.SkippedPeriod{}}
	periods := map[string]string{} // id nodo -> id periodo, per i movimenti
	if len(elementIDs) == 0 {
		return pv, periods, nil
	}
	q := budgetsql.New(tx)
	all, err := q.ElementNodes(ctx, elementIDs)
	if err != nil {
		return nil, nil, err
	}
	var seenPeriod []string
	byPeriod := map[string][]string{}
	for _, m := range all {
		if _, ok := byPeriod[m.PeriodID]; !ok {
			seenPeriod = append(seenPeriod, m.PeriodID)
		}
		byPeriod[m.PeriodID] = append(byPeriod[m.PeriodID], m.ID)
	}
	sort.Strings(seenPeriod)
	for _, pid := range seenPeriod {
		var p *Period
		if lock {
			p, err = s.lockPeriod(ctx, tx, pid)
		} else {
			p, err = s.period(ctx, tx, pid)
		}
		if err != nil {
			return nil, nil, err
		}
		if p.Status == "closed" || p.Status == "closing" {
			pv.SkippedPeriods = append(pv.SkippedPeriods, returnplan.SkippedPeriod{Name: p.Name, Status: p.Status})
			continue
		}
		if err := s.returnLinesOf(ctx, tx, q, p, byPeriod[pid], pv, periods); err != nil {
			return nil, nil, err
		}
	}
	if err := s.areaReturnLines(ctx, tx, elementIDs, pv); err != nil {
		return nil, nil, err
	}
	pv.ByTarget = returnplan.Targets(pv.Lines)
	return pv, periods, nil
}

// returnLinesOf calcola le righe di restituzione dei nodi indicati di un periodo (non chiuso) e le aggiunge all'anteprima.
func (s *Service) returnLinesOf(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, p *Period, ids []string, pv *ReturnPreview, periods map[string]string) error {
	byID, err := s.numberedNodes(ctx, tx, p)
	if err != nil {
		return err
	}
	for _, id := range ids {
		n := byID[id]
		if n == nil || n.ParentID == nil {
			continue
		}
		used := n.OrdersCents + n.SpentCents
		rem := n.AllocatedCents - n.DistributedCents - used
		l := ReturnLine{AllocationID: n.ID, Label: n.Label, PeriodID: p.ID, Period: p.Name, FiscalYear: p.FiscalYear, ParentID: *n.ParentID,
			AllocatedCents: n.AllocatedCents, DistributedCents: n.DistributedCents, UsedCents: used, ReturnCents: max(rem, 0), OverCents: max(-rem, 0)}
		if n.ElementID != nil {
			if key, err := q.ElementKeyIfVisible(ctx, *n.ElementID); err == nil {
				l.ElementKey = key
			}
		}
		if path, err := s.nodePath(ctx, tx, n.ID); err == nil && len(path) > 0 {
			l.ParentLabel = path[len(path)-1]
		}
		if l.ReturnCents > 0 {
			periods[n.ID] = p.ID
		}
		pv.Lines = append(pv.Lines, l)
		pv.TotalCents += l.ReturnCents
	}
	return nil
}

// ElementReturnPreview: cosa tornerebbe chiudendo gli elementi indicati (il progetto e le sue richieste).
func (s *Service) ElementReturnPreview(ctx context.Context, tx pgx.Tx, elementIDs []string) (*ReturnPreview, error) {
	var out *ReturnPreview
	err := WithFinance(ctx, tx, func() error {
		var err error
		out, _, err = s.planReturn(ctx, tx, elementIDs, false)
		return err
	})
	return out, err
}

// returnNodes riporta al padre, con un batch di movimenti, ciò che i nodi degli elementi non hanno usato. I soldi presi
// direttamente da un'area non si spostano: restano suoi e basta liberarli.
func (s *Service) returnNodes(ctx context.Context, tx pgx.Tx, a engine.Actor, elementIDs []string, reason string, res *ReturnResult) error {
	pv, periods, err := s.planReturn(ctx, tx, elementIDs, true)
	if err != nil {
		return err
	}
	res.ReturnPreview, res.BatchID = *pv, db.NewID()
	var touched []string
	for _, l := range pv.Lines {
		if periods[l.AllocationID] == "" {
			continue
		}
		if err := s.addMove(ctx, tx, a, periods[l.AllocationID], move{alloc: l.AllocationID, counterpart: l.ParentID, kind: MoveReturn,
			amount: -l.ReturnCents, batch: res.BatchID, reason: reason}); err != nil {
			return err
		}
		touched = append(touched, l.AllocationID, l.ParentID)
	}
	return s.verifyAll(ctx, tx, touched...)
}

// ReturnUnused scrive i movimenti «return» (un batch solo), scollega i budget dai nodi e lascia
// nell'audit un solo evento con il totale. Senza niente da restituire non scrive movimenti ma scollega
// comunque: il budget di un progetto chiuso non impegna più il suo nodo.
func (s *Service) ReturnUnused(ctx context.Context, tx pgx.Tx, a engine.Actor, elementIDs []string, reason string) (*ReturnResult, error) {
	res := &ReturnResult{}
	err := WithFinance(ctx, tx, func() error {
		if err := s.returnNodes(ctx, tx, a, elementIDs, cmp.Or(strings.TrimSpace(reason), "Restituzione del budget non impegnato"), res); err != nil {
			return err
		}
		if len(elementIDs) > 0 {
			if err := budgetsql.New(tx).UnlinkElementBudgets(ctx, elementIDs); err != nil {
				return err
			}
			if err := s.releaseBudgets(ctx, tx, a, elementIDs); err != nil {
				return err
			}
		}
		first := ""
		if len(elementIDs) > 0 {
			first = elementIDs[0]
			if err := workmoney.TellFreed(ctx, tx, a, first, elementIDs, res.TotalCents); err != nil {
				return err
			}
		}
		return audTyped(ctx, tx, a, "budget.return_unused", "budget_allocation", first, struct {
			BatchID     string   `json:"batch_id"`
			ReturnCents int64    `json:"return_cents"`
			Elements    []string `json:"elements"`
		}{res.BatchID, res.TotalCents, elementIDs})
	})
	return res, err
}

// SaveProjectReturn registra l'operazione (visibile solo a chi ha il permesso della finanza).
func (s *Service) SaveProjectReturn(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID string, returnID *string, res *ReturnResult, reason string) error {
	lines, err := json.Marshal(res.Lines)
	if err != nil {
		return err
	}
	return WithFinance(ctx, tx, func() error {
		return budgetsql.New(tx).InsertProjectReturn(ctx, budgetsql.InsertProjectReturnParams{ID: db.NewID(), ProjectID: projectID, ReturnID: returnID,
			BatchID: res.BatchID, Reason: reason, TotalCents: res.TotalCents, Lines: lines, CreatedBy: sqlval.OptionalString(a.MemberID)})
	})
}

// ProjectReturns elenca le restituzioni del progetto, la più recente prima. Chi chiama ha già il permesso.
func (s *Service) ProjectReturns(ctx context.Context, tx pgx.Tx, projectID string) ([]ProjectReturnRecord, error) {
	out := []ProjectReturnRecord{}
	err := WithFinance(ctx, tx, func() error {
		rows, err := budgetsql.New(tx).ProjectReturns(ctx, projectID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			r := ProjectReturnRecord{ID: row.ID, ReturnID: row.ReturnID, BatchID: row.BatchID, Reason: row.Reason, TotalCents: row.TotalCents, CreatedAt: row.CreatedAt}
			if r.Lines, err = returnplan.ReadLines(row.Lines); err != nil {
				return err
			}
			out = append(out, r)
		}
		return nil
	})
	return out, err
}
