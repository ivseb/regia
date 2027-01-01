package funds

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/funds/internal/fundsql"
	"regia/internal/platform/i18n"
	"regia/internal/platform/sqlval"
)

// Promise sono i soldi approvati per un lavoro in un esercizio dopo il suo primo budget. La finanza li conferma quando prepara
// quell'esercizio, oppure li toglie dicendo perché.
type Promise struct {
	ID          string `json:"id"`
	ElementID   string `json:"element_id"`
	Key         string `json:"key"`
	Title       string `json:"title"`
	Payer       string `json:"payer"`
	FundID      string `json:"fund_id"`
	AmountCents int64  `json:"amount_cents"`
	Status      string `json:"status"` // promised | confirmed | removed
	Note        string `json:"note"`
}

func promises(ctx context.Context, q *fundsql.Queries, periodID string) ([]Promise, error) {
	rows, err := q.Promises(ctx, fundsql.PromisesParams{PeriodID: periodID, HiddenLabel: engine.ConfLabel(ctx)})
	out := make([]Promise, len(rows))
	for i, r := range rows {
		out[i] = Promise{ID: r.ID, ElementID: r.ElementID, Key: r.Ref, Title: r.Title, Payer: r.Payer, FundID: sqlval.Deref(r.FundID),
			AmountCents: r.AmountCents, Status: r.Status, Note: r.Note}
	}
	return out, err
}

// promiseAudit è ciò che resta nel registro di una promessa decisa.
type promiseAudit struct {
	ElementID   string `json:"element_id"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note,omitempty"`
}

func openPromise(ctx context.Context, q *fundsql.Queries, a engine.Actor, id, status string) (fundsql.PromiseForDecisionRow, error) {
	if err := may(a, nil); err != nil {
		return fundsql.PromiseForDecisionRow{}, err
	}
	p, err := q.PromiseForDecision(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, engine.ErrNotFound
	}
	if err == nil && (p.Status != status || !p.Valid) {
		return p, engine.InvalidCode("validation.finance.promise_decided", "id", "nel frattempo questa promessa è cambiata: ricarica la pagina")
	}
	return p, err
}

// Confirm trasforma la promessa in budget approvato del suo esercizio, preso dallo stesso fondo o dalla stessa area. La decisione
// è quella già presa: non serve un'altra approvazione, ma i soldi devono esserci.
func (s *Service) Confirm(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	q := fundsql.New(tx)
	p, err := openPromise(ctx, q, a, id, "promised")
	if err != nil {
		return err
	}
	year, err := q.YearOf(ctx, p.StartsOn)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && year.Status == "closed") {
		return engine.InvalidCode("validation.finance.promise_no_year", "id", "l'esercizio di questi soldi non c'è ancora o è già chiuso")
	}
	if err != nil {
		return err
	}
	in := finance.BudgetInput{Element: p.ElementID, FiscalYearID: year.ID, Kind: "requested"}
	if p.FundID != nil || p.OrgUnitID != nil {
		node, err := q.PayerNode(ctx, fundsql.PayerNodeParams{FiscalYearID: year.ID, FundID: p.FundID, OrgUnitID: p.OrgUnitID})
		if errors.Is(err, pgx.ErrNoRows) {
			return engine.InvalidParam("validation.finance.promise_no_money", "id", "payer", p.Payer,
				"prima metti dei soldi in «%s» per quest'anno", p.Payer)
		}
		if err != nil {
			return err
		}
		in.AllocationID = &node
	}
	if err := s.promisedLines(ctx, tx, a, q, p, &in); err != nil {
		return err
	}
	// Prima si chiude la promessa, così i suoi soldi non contano due volte quando si controlla se il budget ci sta.
	if err := q.ConfirmPromise(ctx, fundsql.ConfirmPromiseParams{ID: p.ID, DecidedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return err
	}
	b, err := s.fin.ApproveDecided(ctx, tx, a, in)
	if err != nil {
		return err
	}
	if err := q.LinkConfirmed(ctx, fundsql.LinkConfirmedParams{ID: p.ID, NewBudgetID: b.ID}); err != nil {
		return err
	}
	if err := logged(ctx, tx, a, "budget.promise.confirm", "budget", p.BudgetID, promiseAudit{ElementID: p.ElementID, AmountCents: p.AmountCents}); err != nil {
		return err
	}
	return s.tell(ctx, tx, a, q, p, notify.PromiseConfirmedEvent, year.Name, "")
}

// promisedLines riempie il budget con le voci promesse. Se il lavoro ha già un budget approvato in quell'esercizio, le voci si
// aggiungono alle sue in una revisione.
func (s *Service) promisedLines(ctx context.Context, tx pgx.Tx, a engine.Actor, q *fundsql.Queries, p fundsql.PromiseForDecisionRow, in *finance.BudgetInput) error {
	current, err := q.ApprovedInYear(ctx, fundsql.ApprovedInYearParams{ElementID: p.ElementID, FiscalYearID: in.FiscalYearID})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if current != "" {
		b, err := s.fin.Budget(ctx, tx, a, current)
		if err != nil {
			return err
		}
		// Tutte le voci di una revisione gravano sullo stesso stanziamento. Cambiarlo sposterebbe anche i soldi già firmati.
		if sqlval.Deref(b.AllocationID) != sqlval.Deref(in.AllocationID) {
			const code = "validation.finance.promise_payer_mismatch"
			return engine.InvalidCode(code, "id", "%s", i18n.Tc(ctx, code))
		}
		in.Kind = "revised"
		for _, l := range b.Lines {
			in.Lines = append(in.Lines, finance.LineInput{CategoryID: l.CategoryID, OrgUnitID: l.OrgUnitID, FundingSourceID: l.FundingSourceID,
				Period: l.Period, AmountCents: l.EffectiveCents, Note: l.Note, Later: l.Later})
		}
	}
	rows, err := q.PromisedLines(ctx, fundsql.PromisedLinesParams{BudgetID: p.BudgetID, YearOffset: p.YearOffset})
	for _, r := range rows {
		in.Lines = append(in.Lines, finance.LineInput{CategoryID: r.CostCategoryID, OrgUnitID: r.OrgUnitID, FundingSourceID: r.FundingSourceID,
			AmountCents: r.AmountCents, Note: r.Note})
	}
	return err
}

// Remove toglie i soldi promessi e lo dice a chi segue il lavoro.
func (s *Service) Remove(ctx context.Context, tx pgx.Tx, a engine.Actor, id, note string) error {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > maxNote {
		return engine.InvalidCode("validation.too_long", "note", "il motivo è troppo lungo")
	}
	q := fundsql.New(tx)
	p, err := openPromise(ctx, q, a, id, "promised")
	if err != nil {
		return err
	}
	if err := q.RemovePromise(ctx, fundsql.RemovePromiseParams{ID: p.ID, Note: note, DecidedBy: sqlval.OptionalString(a.MemberID)}); err != nil {
		return err
	}
	if err := logged(ctx, tx, a, "budget.promise.remove", "budget", p.BudgetID, promiseAudit{p.ElementID, p.AmountCents, note}); err != nil {
		return err
	}
	return s.tell(ctx, tx, a, q, p, notify.PromiseRemovedEvent, p.StartsOn.Format("2006"), note)
}

// Restore rimette una promessa tolta: torna da confermare, e chi aveva saputo che i soldi non c'erano più lo sa.
func (s *Service) Restore(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) error {
	q := fundsql.New(tx)
	p, err := openPromise(ctx, q, a, id, "removed")
	if err != nil {
		return err
	}
	if err := q.RestorePromise(ctx, p.ID); err != nil {
		return err
	}
	if err := logged(ctx, tx, a, "budget.promise.restore", "budget", p.BudgetID, promiseAudit{ElementID: p.ElementID, AmountCents: p.AmountCents}); err != nil {
		return err
	}
	return s.tell(ctx, tx, a, q, p, notify.PromiseRestoredEvent, p.StartsOn.Format("2006"), "")
}

// promiseNotice è l'avviso a chi segue il lavoro.
type promiseNotice struct {
	Event       string `json:"event"`
	Year        string `json:"year"`
	AmountCents int64  `json:"amount_cents"`
	Note        string `json:"note"`
}

func (s *Service) tell(ctx context.Context, tx pgx.Tx, a engine.Actor, q *fundsql.Queries, p fundsql.PromiseForDecisionRow, event, year, note string) error {
	who, err := q.WhoFollows(ctx, p.ElementID)
	if err != nil {
		return err
	}
	if p.CreatedBy != nil {
		who = append(who, *p.CreatedBy)
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: p.ElementID, ActorID: a.MemberID, Members: who},
		promiseNotice{Event: event, Year: year, AmountCents: p.AmountCents, Note: note})
	return err
}
