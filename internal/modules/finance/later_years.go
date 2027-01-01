package finance

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/modules/finance/internal/shares"
)

// Un lavoro può costare anche negli esercizi dopo. Si approva tutto insieme, ma solo l'anno del budget prende i soldi: gli
// altri restano promessi, e la finanza li conferma quando prepara il loro anno (pacchetto funds).

// MaxLaterYears: quanti esercizi dopo quello del budget si possono indicare.
const MaxLaterYears = 5

// LaterAmount è quanto costa una voce in uno degli esercizi dopo; Offset 1 è quello subito dopo il budget.
type LaterAmount struct {
	Offset      int   `json:"offset"`
	AmountCents int64 `json:"amount_cents"`
}

func loadLater(ctx context.Context, tx pgx.Tx, budgetID string, lines []Line) error {
	rows, err := budgetsql.New(tx).BudgetLaterAmounts(ctx, budgetID)
	if err != nil {
		return err
	}
	at := make(map[string]int, len(lines))
	for i, l := range lines {
		at[l.ID] = i
	}
	for _, r := range rows {
		l := &lines[at[r.LineID]]
		l.Later = append(l.Later, LaterAmount{Offset: int(r.YearOffset), AmountCents: r.AmountCents})
	}
	return nil
}

func saveLater(ctx context.Context, q *budgetsql.Queries, lineID, field string, later []LaterAmount) error {
	seen := map[int]bool{}
	for _, y := range later {
		if y.AmountCents < 0 {
			return engine.InvalidCode("validation.not_negative", field, "l'importo non può essere negativo")
		}
		if y.Offset < 1 || y.Offset > MaxLaterYears || seen[y.Offset] {
			return engine.InvalidValue(field, "anno non ammesso")
		}
		seen[y.Offset] = true
		if y.AmountCents == 0 {
			continue
		}
		if err := q.InsertLaterAmount(ctx, budgetsql.InsertLaterAmountParams{LineID: lineID, YearOffset: int16(y.Offset), AmountCents: y.AmountCents}); err != nil {
			return err
		}
	}
	return nil
}

// linesCost: quanto costano le voci in tutto, anni dopo compresi.
func linesCost(in []LineInput) (sum int64) {
	for _, l := range in {
		sum += l.AmountCents
		for _, y := range l.Later {
			sum += y.AmountCents
		}
	}
	return sum
}

// reduceLines riduce in proporzione tutti gli importi, di ogni anno, perché insieme facciano target.
func reduceLines(ctx context.Context, q *budgetsql.Queries, lines []Line, target int64) error {
	now, later := yearAmounts(lines)
	parts := shares.ByAmount(target, append(now, later...))
	return setYearAmounts(ctx, q, lines, parts[:len(now)], parts[len(now):])
}

// yearAmounts separa gli importi dell'anno del budget da quelli degli anni dopo, nell'ordine delle voci.
func yearAmounts(lines []Line) (now, later []int64) {
	for _, l := range lines {
		now = append(now, l.AmountCents)
		for _, y := range l.Later {
			later = append(later, y.AmountCents)
		}
	}
	return now, later
}

func setYearAmounts(ctx context.Context, q *budgetsql.Queries, lines []Line, now, later []int64) error {
	i := 0
	for n, l := range lines {
		if err := q.SetLineAmount(ctx, budgetsql.SetLineAmountParams{ID: l.ID, AmountCents: now[n]}); err != nil {
			return err
		}
		for _, y := range l.Later {
			var err error
			if later[i] > 0 {
				err = q.SetLaterAmount(ctx, budgetsql.SetLaterAmountParams{LineID: l.ID, YearOffset: int16(y.Offset), AmountCents: later[i]})
			} else {
				err = q.DropLaterAmount(ctx, budgetsql.DropLaterAmountParams{LineID: l.ID, YearOffset: int16(y.Offset)})
			}
			if err != nil {
				return err
			}
			i++
		}
	}
	return nil
}

// ResizeDraft porta la bozza del budget di una richiesta all'importo deciso confrontandola con le altre: in proporzione, voce
// per voce. Senza una bozza non fa niente. Chi chiama ha già controllato chi decide.
func (s *Service) ResizeDraft(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID, fyID string, cents, laterCents int64) error {
	q := budgetsql.New(tx)
	id, err := q.DraftOf(ctx, budgetsql.DraftOfParams{ElementID: elementID, FiscalYearID: fyID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	ls, err := lines(ctx, tx, id)
	if err != nil {
		return err
	}
	now, later := yearAmounts(ls)
	if err := setYearAmounts(ctx, q, ls, shares.ByAmount(cents, now), shares.ByAmount(laterCents, later)); err != nil {
		return err
	}
	if len(later) == 0 && laterCents > 0 && len(ls) > 0 { // gli anni dopo erano stati tolti: tornano sulla prima voce, l'anno dopo
		if err := q.AddLaterAmount(ctx, budgetsql.AddLaterAmountParams{LineID: ls[0].ID, AmountCents: laterCents}); err != nil {
			return err
		}
	}
	return audTyped(ctx, tx, actor, "budget.resize", "budget", id, struct {
		TotalCents int64 `json:"total_cents"`
		LaterCents int64 `json:"later_cents"`
	}{cents, laterCents})
}

// openBudgetApproval apre l'approvazione di un budget: la decide l'organo del fondo che lo paga, se il fondo ne ha uno,
// altrimenti le regole dei budget. Vuoto se non c'è nessuna regola.
func (s *Service) openBudgetApproval(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, b *Budget, label string, total int64) (string, error) {
	fund, err := budgetsql.New(tx).BudgetFund(ctx, b.ID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if fund.BodyID == "" {
		return s.ap.OpenSubject(ctx, tx, actor, el, subjectBudget, PolicyBudget, label, total)
	}
	rule := approval.Rule{Steps: []approval.Step{{Approvers: []approval.Approver{{Body: fund.BodyID}}}}}
	return s.ap.OpenSubjectRule(ctx, tx, actor, el, subjectBudget, label, total, rule)
}

// held è la campagna che tiene ferma questa bozza: se la gara è per un fondo, solo quando paga quel fondo.
func (s *Service) held(ctx context.Context, tx pgx.Tx, b *Budget) (*Waiting, error) {
	w, err := s.waiting(ctx, tx, b.Kind, b.ElementID, b.FiscalYearID)
	if err != nil || w == nil || w.FundID == "" {
		return w, err
	}
	fund, err := budgetsql.New(tx).BudgetFund(ctx, b.ID)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && fund.ID != w.FundID) {
		return nil, nil
	}
	return w, err
}

// ApproveDecided approva un budget su cui la decisione è già stata presa: soldi promessi l'anno prima, che la finanza conferma.
func (s *Service) ApproveDecided(ctx context.Context, tx pgx.Tx, actor engine.Actor, in BudgetInput) (*Budget, error) {
	if err := requireWrite(actor); err != nil {
		return nil, err
	}
	b, err := s.CreateBudget(ctx, tx, actor, in)
	if err != nil {
		return nil, err
	}
	if err := s.approve(ctx, tx, actor, b.ID); err != nil {
		return nil, err
	}
	return s.Budget(ctx, tx, actor, b.ID)
}
