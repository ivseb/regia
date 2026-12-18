package finance

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// Restituzione del budget non impegnato di un progetto o di una richiesta che si chiude («Chiudi e
// restituisci», ritorno alla richiesta).
//
// Per ogni stanziamento dell'elemento (nodo «element» dell'albero, in un periodo non chiuso) la parte
// che non serve più torna al padre con un movimento «return», tutti nello stesso batch e con la
// motivazione. «Impegnato», qui, è quello che il modulo già chiama consumato o ordinato: il maggiore tra
// gli ordini aperti (cost_rollups «committed») e il consuntivo (cost_rollups «actual»), come per i nodi
// nell'albero (computeNumbers) ma SENZA il budget di progetto approvato: quello è il piano che si
// abbandona, non un impegno. Per questo, alla conferma, i budget collegati agli stanziamenti si scollegano
// (come «Scollega» dalla pagina del budget): non impegnano più un nodo che si è ristretto.
//
//	restituibile = stanziato - ripartito ai figli - max(ordini, consuntivo)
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
	rows, err := tx.Query(ctx, `select a.id::text, a.period_id::text from budget_allocations a
		join budget_periods p on p.tenant_id = a.tenant_id and p.id = a.period_id
		where a.kind = 'element' and not a.archived and a.element_id::text = any($1)
		order by p.start_date, a.id`, elementIDs)
	if err != nil {
		return nil, nil, err
	}
	type mine struct{ alloc, period string }
	var all []mine
	var seenPeriod []string
	byPeriod := map[string][]string{}
	for rows.Next() {
		var m mine
		if err := rows.Scan(&m.alloc, &m.period); err != nil {
			rows.Close()
			return nil, nil, err
		}
		all = append(all, m)
		if _, ok := byPeriod[m.period]; !ok {
			seenPeriod = append(seenPeriod, m.period)
		}
		byPeriod[m.period] = append(byPeriod[m.period], m.alloc)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, nil, err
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
		nodes, err := s.loadNodes(ctx, tx, pid)
		if err != nil {
			return nil, nil, err
		}
		if _, err := s.computeNumbers(ctx, tx, p, nodes); err != nil {
			return nil, nil, err
		}
		byID := map[string]*Node{}
		for _, n := range nodes {
			byID[n.ID] = n
		}
		for _, id := range byPeriod[pid] {
			n := byID[id]
			if n == nil || n.ParentID == nil {
				continue
			}
			used := max(n.OrdersCents, n.SpentCents)
			rem := n.AllocatedCents - n.DistributedCents - used
			l := ReturnLine{AllocationID: n.ID, Label: n.Label, PeriodID: pid, Period: p.Name, FiscalYear: p.FiscalYear, ParentID: *n.ParentID,
				AllocatedCents: n.AllocatedCents, DistributedCents: n.DistributedCents, UsedCents: used, Warnings: []string{}}
			if n.ElementID != nil {
				_ = tx.QueryRow(ctx, "select "+engine.ConfText("e", "coalesce(e.ref, '')")+" from elements e where e.id = $1", *n.ElementID).Scan(&l.ElementKey)
			}
			if path, err := s.nodePath(ctx, tx, n.ID); err == nil && len(path) > 0 {
				l.ParentLabel = path[len(path)-1]
			}
			switch {
			case rem > 0:
				l.ReturnCents = rem
			case rem < 0:
				l.Warnings = append(l.Warnings, fmt.Sprintf("impegnato oltre lo stanziamento di %s", money(-rem)))
			}
			if l.ReturnCents > 0 {
				periods[n.ID] = pid
			}
			pv.Lines = append(pv.Lines, l)
			pv.TotalCents += l.ReturnCents
		}
	}
	targets := map[string]*ReturnTarget{}
	var order []string
	for _, l := range pv.Lines {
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
		pv.ByTarget = append(pv.ByTarget, *targets[id])
	}
	var linked []string
	for _, m := range all {
		linked = append(linked, m.alloc)
	}
	if len(linked) > 0 {
		if err := tx.QueryRow(ctx, `select count(*)::int from budgets where allocation_id::text = any($1) and status <> 'superseded'`, linked).Scan(&pv.UnlinkedBudgets); err != nil {
			return nil, nil, err
		}
	}
	return pv, periods, nil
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
				amount: -l.ReturnCents, batch: res.BatchID, reason: firstNonEmpty(reason, "Restituzione del budget non impegnato")}); err != nil {
				return err
			}
			touched = append(touched, l.AllocationID, l.ParentID)
		}
		if err := s.verifyAll(ctx, tx, touched...); err != nil {
			return err
		}
		if len(elementIDs) > 0 {
			if _, err := tx.Exec(ctx, `update budgets set allocation_id = null, allocation_auto = false, allocation_declined = true
				where status <> 'superseded' and allocation_id in (select id from budget_allocations where kind = 'element' and element_id::text = any($1))`, elementIDs); err != nil {
				return err
			}
		}
		first := ""
		if len(elementIDs) > 0 {
			first = elementIDs[0]
		}
		return s.aud(ctx, tx, a, "budget.return_unused", "budget_allocation", first, map[string]any{"batch_id": res.BatchID,
			"return_cents": pv.TotalCents, "elements": elementIDs, "unlinked_budgets": pv.UnlinkedBudgets})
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
		_, err := tx.Exec(ctx, `insert into project_budget_returns (tenant_id, id, project_id, return_id, batch_id, reason, total_cents, lines, created_by)
			values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8)`,
			db.NewID(), projectID, returnID, res.BatchID, reason, res.TotalCents, lines, sqlval.Nullable(a.MemberID))
		return err
	})
}

// ProjectReturns elenca le restituzioni del progetto, la più recente prima. Chi chiama ha già il permesso.
func (s *Service) ProjectReturns(ctx context.Context, tx pgx.Tx, projectID string) ([]ProjectReturnRecord, error) {
	out := []ProjectReturnRecord{}
	err := withFinance(ctx, tx, func() error {
		rows, err := tx.Query(ctx, `select id::text, return_id::text, batch_id::text, reason, total_cents, lines, created_at
			from project_budget_returns where project_id::text = $1 order by created_at desc`, projectID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ProjectReturnRecord
			var raw []byte
			if err := rows.Scan(&r.ID, &r.ReturnID, &r.BatchID, &r.Reason, &r.TotalCents, &raw, &r.CreatedAt); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &r.Lines); err != nil {
				return err
			}
			if r.Lines == nil {
				r.Lines = []ReturnLine{}
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}
