package finance

import (
	"cmp"
	"context"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
)

// WorkMoney sono i soldi di un lavoro in un esercizio, con le cinque parole usate ovunque: stima, approvato, ordinato
// (ancora da fatturare), speso e ciò che resta. Un lavoro è una richiesta con il progetto che la realizza.
type WorkMoney struct {
	ElementID    string `json:"element_id"`
	ElementKey   string `json:"element_key"`
	ElementTitle string `json:"element_title"`
	// Restricted: il lavoro è riservato e chi guarda non lo vede: restano gli importi.
	Restricted bool `json:"restricted,omitempty"`
	IsProject  bool `json:"is_project"`
	// BudgetKey: la richiesta (o il progetto) su cui si chiede il budget.
	BudgetKey         string `json:"budget_key"`
	EstimateLowCents  int64  `json:"estimate_low_cents"` // 0 = nessuna stima
	EstimateHighCents int64  `json:"estimate_high_cents"`
	ApprovedCents     int64  `json:"approved_cents"`
	ReturnedCents     int64  `json:"returned_cents"` // tornato all'area alla fine del lavoro: non è più nell'approvato
	PendingCents      int64  `json:"pending_cents"`  // inviato e non ancora deciso
	OrderedCents      int64  `json:"ordered_cents"`
	SpentCents        int64  `json:"spent_cents"`
	// LeftCents: approvato meno ordinato e speso; negativo se il lavoro è oltre il suo budget.
	LeftCents int64  `json:"left_cents"`
	Areas     string `json:"areas"` // le aree che pagano, separate da virgola
}

// YearMoney è il quadro di un esercizio: i soldi dell'azienda e quelli di ogni lavoro.
type YearMoney struct {
	FiscalYearID  string `json:"fiscal_year_id"`
	FiscalYear    string `json:"fiscal_year"`
	Currency      string `json:"currency"`
	EnvelopeCents *int64 `json:"envelope_cents"`
	SpentCents    int64  `json:"spent_cents"`
	OrderedCents  int64  `json:"ordered_cents"`
	// ToSpendCents: approvato e non ancora ordinato né speso, senza compensare chi è oltre il budget con chi ha un avanzo.
	ToSpendCents int64 `json:"to_spend_cents"`
	PendingCents int64 `json:"pending_cents"`
	// FreeCents: ciò che si può ancora dare; nullo se l'esercizio non ha un budget.
	FreeCents *int64      `json:"free_cents"`
	Works     []WorkMoney `json:"works"`
}

// YearMoneyOf calcola il quadro di un esercizio (vuoto = quello di oggi, o l'ultimo che c'è). Con element c'è un solo
// lavoro, quello a cui l'elemento appartiene, anche se non ha ancora soldi: serve a dire che effetto avrà una spesa.
func (s *Service) YearMoneyOf(ctx context.Context, tx pgx.Tx, actor engine.Actor, fyID, element string) (*YearMoney, error) {
	if err := requireRead(actor); err != nil {
		return nil, err
	}
	fy, err := s.pickYear(ctx, tx, fyID)
	if err != nil {
		return nil, err
	}
	base, err := BaseCurrency(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &YearMoney{Currency: base, Works: []WorkMoney{}}
	if fy == nil {
		return out, nil
	}
	out.FiscalYearID, out.FiscalYear, out.EnvelopeCents = fy.ID, fy.Name, fy.EnvelopeCents
	start, err := time.Parse(time.DateOnly, fy.Start)
	if err != nil {
		return nil, err
	}
	end, err := time.Parse(time.DateOnly, fy.End)
	if err != nil {
		return nil, err
	}
	q := allocsql.New(tx)
	rows, err := q.WorksMoney(ctx, allocsql.WorksMoneyParams{YearStart: start, YearEnd: end, FiscalYearID: fy.ID})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.add(r)
	}
	if out.EnvelopeCents != nil {
		free := *out.EnvelopeCents - out.SpentCents - out.OrderedCents - out.ToSpendCents - out.PendingCents
		out.FreeCents = &free
	}
	if element != "" {
		if rows, err = s.onlyWork(ctx, tx, actor, q, rows, element); err != nil {
			return nil, err
		}
	}
	out.Works, err = workCards(ctx, q, rows, fy.ID, base)
	return out, err
}

func moneyOf(r allocsql.WorksMoneyRow) workMoney {
	return workMoney{budget: r.ApprovedCents, spent: r.SpentCents, orders: r.OrdersCents, pending: r.PendingCents, replaced: r.ReplacedCents}
}

func (y *YearMoney) add(r allocsql.WorksMoneyRow) {
	y.SpentCents += r.SpentCents
	y.OrderedCents += r.OrdersCents
	y.PendingCents += moneyOf(r).more()
	y.ToSpendCents += max(r.ApprovedCents-r.SpentCents-r.OrdersCents, 0)
}

// outsideAreas dice quanto del periodo usano i lavori fuori da ogni area: budget approvati o in approvazione senza area e
// spese di chi non ha un budget. È la differenza tra tutti i lavori e ciò che la radice già conta, così il libero delle
// aree e quello della panoramica sono lo stesso numero. È un aggregato: vale per chiunque veda la radice.
func (s *Service) outsideAreas(ctx context.Context, tx pgx.Tx, p *Period, root *Node) (workTotals, error) {
	var out workTotals
	err := WithFinance(ctx, tx, func() error {
		rows, err := allocsql.New(tx).WorksMoney(ctx, allocsql.WorksMoneyParams{YearStart: p.start, YearEnd: p.end, FiscalYearID: p.FiscalYearID})
		for _, r := range rows {
			out.spent += r.SpentCents
			out.orders += r.OrdersCents
			out.approved += r.ApprovedCents
			out.pending += moneyOf(r).more()
			out.used += moneyOf(r).used()
		}
		return err
	})
	out.spent -= root.SpentCents
	out.orders -= root.OrdersCents
	out.approved -= root.ApprovedCents
	out.pending -= root.PendingCents
	out.used -= root.CommittedCents
	return out, err
}

// workTotals somma i soldi di più lavori; used è il più grande tra approvato e già ordinato o speso, lavoro per lavoro.
type workTotals struct{ spent, orders, approved, pending, used int64 }

func (n *Node) addOutside(o workTotals) {
	n.SpentCents += o.spent
	n.OrdersCents += o.orders
	n.ApprovedCents += o.approved
	n.PendingCents += o.pending
	n.CommittedCents += o.used
	n.ForecastCents += o.used
	n.ResidualCents -= o.used
	n.ReserveCents -= o.used
}

// onlyWork tiene il solo lavoro dell'elemento, o una riga a zero se non ha ancora né budget né costi.
func (s *Service) onlyWork(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *allocsql.Queries, rows []allocsql.WorksMoneyRow, element string) ([]allocsql.WorksMoneyRow, error) {
	el, err := s.eng.Get(ctx, tx, actor, element)
	if err != nil {
		return nil, err
	}
	work, err := q.WorkOfElement(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if r.Work == work {
			return []allocsql.WorksMoneyRow{r}, nil
		}
	}
	return []allocsql.WorksMoneyRow{{Work: work}}, nil
}

// workCards dà un nome ai lavori e li ordina: prima chi è oltre il budget, poi per approvato e titolo.
func workCards(ctx context.Context, q *allocsql.Queries, rows []allocsql.WorksMoneyRow, fyID, currency string) ([]WorkMoney, error) {
	ids := make([]string, len(rows))
	money := make(map[string]allocsql.WorksMoneyRow, len(rows))
	for i, r := range rows {
		ids[i], money[r.Work] = r.Work, r
	}
	cards, err := q.WorkCards(ctx, allocsql.WorkCardsParams{Works: ids, FiscalYearID: fyID, Currency: currency})
	if err != nil {
		return nil, err
	}
	out := make([]WorkMoney, len(cards))
	for i, c := range cards {
		m := money[c.Work]
		if kept := keptOf(m.ReleasedCents, m.SpentCents+m.OrdersCents-m.ApprovedCents); kept > 0 {
			m.ApprovedCents, m.ReturnedCents = m.ApprovedCents+kept, m.ReturnedCents+m.ReleasedCents-kept
		}
		out[i] = WorkMoney{ElementID: c.ElementID, ElementKey: c.ElementKey, ElementTitle: c.ElementTitle, Restricted: c.Restricted,
			IsProject: c.IsProject, BudgetKey: c.BudgetKey, EstimateLowCents: c.LowCents, EstimateHighCents: c.HighCents, ApprovedCents: m.ApprovedCents,
			ReturnedCents: m.ReturnedCents, PendingCents: m.PendingCents, OrderedCents: m.OrdersCents, SpentCents: m.SpentCents,
			LeftCents: m.ApprovedCents - m.OrdersCents - m.SpentCents, Areas: c.Areas}
		if c.Restricted {
			out[i].ElementID, out[i].BudgetKey, out[i].EstimateLowCents, out[i].EstimateHighCents = "", "", 0, 0
		}
	}
	slices.SortStableFunc(out, func(a, b WorkMoney) int {
		switch {
		case min(a.LeftCents, 0) != min(b.LeftCents, 0):
			return cmp.Compare(min(a.LeftCents, 0), min(b.LeftCents, 0))
		case a.ApprovedCents != b.ApprovedCents:
			return cmp.Compare(b.ApprovedCents, a.ApprovedCents)
		}
		return strings.Compare(a.ElementTitle, b.ElementTitle)
	})
	return out, nil
}

// pickYear sceglie l'esercizio indicato, o quello di oggi, o il più recente; nullo se non ce ne sono.
func (s *Service) pickYear(ctx context.Context, tx pgx.Tx, id string) (*FiscalYear, error) {
	years, err := s.FiscalYears(ctx, tx)
	if err != nil {
		return nil, err
	}
	day := today().Format(time.DateOnly)
	for i, y := range years {
		if y.ID == id || (id == "" && y.Start <= day && y.End >= day) {
			return &years[i], nil
		}
	}
	if id != "" {
		return nil, engine.ErrNotFound
	}
	if len(years) == 0 {
		return nil, nil
	}
	return &years[0], nil
}
