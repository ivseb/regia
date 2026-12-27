package finance

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Restituzione del budget non impegnato di un progetto o di una richiesta che si chiude («Chiudi e
// restituisci», ritorno alla richiesta).
//
// Per ogni stanziamento dell'elemento (nodo «element» dell'albero, in un periodo non chiuso) la parte
// che non serve più torna al padre con un movimento «return», tutti nello stesso batch e con la
// motivazione. «Impegnato», qui, è quello che il modulo già chiama consumato o ordinato: la somma di
// ordini ancora da fatturare (cost_rollups «committed») e consuntivo (cost_rollups «actual»), come per i nodi
// nell'albero (computeNumbers) ma SENZA il budget di progetto approvato: quello è il piano che si
// abbandona, non un impegno. Per questo, alla conferma, i budget collegati agli stanziamenti si scollegano
// (come «Scollega» dalla pagina del budget): non impegnano più un nodo che si è ristretto.
//
//	restituibile = stanziato - ripartito ai figli - (ordini da fatturare + consuntivo)
//
// L'anteprima e la conferma girano con il permesso della finanza (withFinance): chi chiude un progetto
// non vede l'albero sopra il suo nodo. Chi può chiamarle lo decide il chiamante (modulo ritorno).

// ReturnLine è un nodo dell'elemento da cui qualcosa torna al padre.
type ReturnLine struct {
	AllocationID     string   `json:"allocation_id"`
	ElementKey       string   `json:"element_key"`
	Label            string   `json:"label"`
	PeriodID         string   `json:"period_id"`
	Period           string   `json:"period"`
	FiscalYear       string   `json:"fiscal_year"`
	ParentID         string   `json:"parent_id"`
	ParentLabel      string   `json:"parent_label"`
	AllocatedCents   int64    `json:"allocated_cents"`
	DistributedCents int64    `json:"distributed_cents"`
	UsedCents        int64    `json:"used_cents"` // impegnato: ordini o consuntivo, il maggiore
	ReturnCents      int64    `json:"return_cents"`
	Warnings         []string `json:"warnings"`
}

// ReturnTarget: il padre che riceve e quanto.
type ReturnTarget struct {
	ParentID    string `json:"parent_id"`
	ParentLabel string `json:"parent_label"`
	Period      string `json:"period"`
	FiscalYear  string `json:"fiscal_year"`
	Cents       int64  `json:"cents"`
}

// ReturnPreview è ciò che tornerebbe e a chi.
type ReturnPreview struct {
	Lines      []ReturnLine `json:"lines"`
	TotalCents int64        `json:"total_cents"`
	// ByTarget: quanto torna a ciascun padre («74 k€ al plafond 2027 della Direzione Sinistri»).
	ByTarget []ReturnTarget `json:"by_target"`
	// UnlinkedBudgets: budget collegati agli stanziamenti che si scollegano alla conferma.
	UnlinkedBudgets int      `json:"unlinked_budgets"`
	Warnings        []string `json:"warnings"`
}

// ReturnResult è l'esito della conferma.
type ReturnResult struct {
	BatchID string `json:"batch_id"`
	ReturnPreview
}

// planReturn calcola le righe; con lock blocca prima i periodi coinvolti (in ordine, per non incrociare le attese).
func (s *Service) planReturn(ctx context.Context, tx pgx.Tx, elementIDs []string, lock bool) (*ReturnPreview, map[string]string, error) {
	pv := &ReturnPreview{Lines: []ReturnLine{}, ByTarget: []ReturnTarget{}, Warnings: []string{}}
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
			pv.Warnings = append(pv.Warnings, fmt.Sprintf("il periodo %s è %s: lì non si restituisce niente", p.Name, map[string]string{"closed": "chiuso", "closing": "in chiusura"}[p.Status]))
			continue
		}
		if err := s.returnLinesOf(ctx, tx, q, p, byPeriod[pid], pv, periods); err != nil {
			return nil, nil, err
		}
	}
	pv.ByTarget = returnTargets(pv.Lines)
	var linked []string
	for _, m := range all {
		linked = append(linked, m.ID)
	}
	if len(linked) > 0 {
		n, err := q.CountLinkedBudgets(ctx, linked)
		if err != nil {
			return nil, nil, err
		}
		pv.UnlinkedBudgets = int(n)
	}
	return pv, periods, nil
}

// returnTargets raggruppa per padre ciò che torna, nell'ordine in cui compaiono i padri.
func returnTargets(lines []ReturnLine) []ReturnTarget {
	out := []ReturnTarget{}
	targets := map[string]*ReturnTarget{}
	var order []string
	for _, l := range lines {
		if l.ReturnCents == 0 {
			continue
		}
		t := targets[l.ParentID]
		if t == nil {
			t = &ReturnTarget{ParentID: l.ParentID, ParentLabel: l.ParentLabel, Period: l.Period, FiscalYear: l.FiscalYear}
			targets[l.ParentID] = t
			order = append(order, l.ParentID)
		}
		t.Cents += l.ReturnCents
	}
	for _, id := range order {
		out = append(out, *targets[id])
	}
	return out
}

// returnLinesOf calcola le righe di restituzione dei nodi indicati di un periodo (non chiuso) e le aggiunge all'anteprima.
func (s *Service) returnLinesOf(ctx context.Context, tx pgx.Tx, q *budgetsql.Queries, p *Period, ids []string, pv *ReturnPreview, periods map[string]string) error {
	nodes, err := s.loadNodes(ctx, tx, p.ID)
	if err != nil {
		return err
	}
	if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
		return err
	}
	byID := map[string]*Node{}
	for _, n := range nodes {
		byID[n.ID] = n
	}
	for _, id := range ids {
		n := byID[id]
		if n == nil || n.ParentID == nil {
			continue
		}
		used := n.OrdersCents + n.SpentCents
		rem := n.AllocatedCents - n.DistributedCents - used
		l := ReturnLine{AllocationID: n.ID, Label: n.Label, PeriodID: p.ID, Period: p.Name, FiscalYear: p.FiscalYear, ParentID: *n.ParentID,
			AllocatedCents: n.AllocatedCents, DistributedCents: n.DistributedCents, UsedCents: used, Warnings: []string{}}
		if n.ElementID != nil {
			if key, err := q.ElementKeyIfVisible(ctx, *n.ElementID); err == nil {
				l.ElementKey = key
			}
		}
		if path, err := s.nodePath(ctx, tx, n.ID); err == nil && len(path) > 0 {
			l.ParentLabel = path[len(path)-1]
		}
		switch {
		case rem > 0:
			l.ReturnCents = rem
		case rem < 0:
			l.Warnings = append(l.Warnings, fmt.Sprintf("approvato o speso oltre il budget di %s", money(-rem)))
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
	err := withFinance(ctx, tx, func() error {
		var err error
		out, _, err = s.planReturn(ctx, tx, elementIDs, false)
		return err
	})
	return out, err
}

// ReturnUnused scrive i movimenti «return» (un batch solo), scollega i budget dai nodi e lascia
// nell'audit un solo evento con il totale. Senza niente da restituire non scrive movimenti ma scollega
// comunque: il budget di un progetto chiuso non impegna più il suo nodo.
func (s *Service) ReturnUnused(ctx context.Context, tx pgx.Tx, a engine.Actor, elementIDs []string, reason string) (*ReturnResult, error) {
	res := &ReturnResult{}
	err := withFinance(ctx, tx, func() error {
		pv, periods, err := s.planReturn(ctx, tx, elementIDs, true)
		if err != nil {
			return err
		}
		res.ReturnPreview = *pv
		res.BatchID = db.NewID()
		var touched []string
		for _, l := range pv.Lines {
			if l.ReturnCents == 0 {
				continue
			}
			if err := s.addMove(ctx, tx, a, periods[l.AllocationID], move{alloc: l.AllocationID, counterpart: l.ParentID, kind: MoveReturn,
				amount: -l.ReturnCents, batch: res.BatchID, reason: cmp.Or(strings.TrimSpace(reason), "Restituzione del budget non impegnato")}); err != nil {
				return err
			}
			touched = append(touched, l.AllocationID, l.ParentID)
		}
		if err := s.verifyAll(ctx, tx, touched...); err != nil {
			return err
		}
		if len(elementIDs) > 0 {
			if err := budgetsql.New(tx).UnlinkElementBudgets(ctx, elementIDs); err != nil {
				return err
			}
		}
		first := ""
		if len(elementIDs) > 0 {
			first = elementIDs[0]
		}
		return audTyped(ctx, tx, a, "budget.return_unused", "budget_allocation", first, struct {
			BatchID         string   `json:"batch_id"`
			ReturnCents     int64    `json:"return_cents"`
			Elements        []string `json:"elements"`
			UnlinkedBudgets int      `json:"unlinked_budgets"`
		}{res.BatchID, pv.TotalCents, elementIDs, pv.UnlinkedBudgets})
	})
	return res, err
}

// ProjectReturnRecord è la restituzione registrata alla chiusura di un progetto.
type ProjectReturnRecord struct {
	ID         string       `json:"id"`
	ReturnID   *string      `json:"return_id"`
	BatchID    string       `json:"batch_id"`
	Reason     string       `json:"reason"`
	TotalCents int64        `json:"total_cents"`
	Lines      []ReturnLine `json:"lines"`
	CreatedAt  time.Time    `json:"created_at"`
}

// SaveProjectReturn registra l'operazione (visibile solo a chi ha il permesso della finanza).
func (s *Service) SaveProjectReturn(ctx context.Context, tx pgx.Tx, a engine.Actor, projectID string, returnID *string, res *ReturnResult, reason string) error {
	lines, err := json.Marshal(res.Lines)
	if err != nil {
		return err
	}
	return withFinance(ctx, tx, func() error {
		return budgetsql.New(tx).InsertProjectReturn(ctx, budgetsql.InsertProjectReturnParams{ID: db.NewID(), ProjectID: projectID, ReturnID: returnID,
			BatchID: res.BatchID, Reason: reason, TotalCents: res.TotalCents, Lines: lines, CreatedBy: sqlval.OptionalString(a.MemberID)})
	})
}

// ProjectReturns elenca le restituzioni del progetto, la più recente prima. Chi chiama ha già il permesso.
func (s *Service) ProjectReturns(ctx context.Context, tx pgx.Tx, projectID string) ([]ProjectReturnRecord, error) {
	out := []ProjectReturnRecord{}
	err := withFinance(ctx, tx, func() error {
		rows, err := budgetsql.New(tx).ProjectReturns(ctx, projectID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			r := ProjectReturnRecord{ID: row.ID, ReturnID: row.ReturnID, BatchID: row.BatchID, Reason: row.Reason, TotalCents: row.TotalCents, CreatedAt: row.CreatedAt}
			if err := json.Unmarshal(row.Lines, &r.Lines); err != nil {
				return err
			}
			if r.Lines == nil {
				r.Lines = []ReturnLine{}
			}
			out = append(out, r)
		}
		return nil
	})
	return out, err
}
