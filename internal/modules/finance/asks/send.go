package asks

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/engine/visibility"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/asks/internal/asksql"
	"regia/internal/modules/finance/internal/shares"
	"regia/internal/modules/finance/internal/workmoney"
	"regia/internal/platform/db"
	"regia/internal/platform/sqlval"
)

// preparing: chi chiede i soldi può non vedere l'elemento che ha il budget, nemmeno se è riservato, ma la versione nasce comunque a
// suo nome. Vale solo qui: legge come chi controlla, non riceve permessi di finanza e di ciò che legge non torna niente a chi chiede.
func preparing(a engine.Actor) engine.Actor {
	a.Permissions = append(slices.Clone(a.Permissions), "element.read", "audit.read")
	a.Person = false
	return a
}

// send prepara la versione, se non c'è ancora, e la manda alla firma. own: la manda chi ha fatto la domanda, e allora non può
// approvarsela. Se non parte la domanda resta da inviare con il motivo, e lo sa chi gestisce i budget.
func (s *Service) send(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, own bool) (*Answer, error) {
	row, err := asksql.New(tx).LockAsk(ctx, id)
	if err != nil {
		return nil, err
	}
	var why *Blocked
	err = finance.WithFinance(ctx, tx, func() error {
		if row.BudgetID == nil {
			if why, err = attempt(ctx, tx, func(tx pgx.Tx) error { return s.prepare(ctx, tx, a, &row) }); err != nil || why != nil {
				return err
			}
		}
		why, err = attempt(ctx, tx, func(tx pgx.Tx) error {
			submit := s.fin.Submit
			if own {
				submit = s.fin.SubmitFor
			}
			_, err := submit(ctx, tx, preparing(a), *row.BudgetID)
			return err
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	if why != nil {
		return &Answer{Status: StatusToSend, Blocked: why}, s.block(ctx, tx, a, row, *why)
	}
	row, err = asksql.New(tx).LockAsk(ctx, id)
	return &Answer{Status: row.Status}, err
}

// attempt prova un passo: se una regola lo ferma torna il motivo, e di quel passo non resta niente.
func attempt(ctx context.Context, tx pgx.Tx, step func(pgx.Tx) error) (*Blocked, error) {
	sp, err := tx.Begin(ctx)
	if err != nil {
		return nil, err
	}
	err = step(sp)
	if err == nil {
		return nil, sp.Commit(ctx)
	}
	if rbErr := sp.Rollback(ctx); rbErr != nil {
		return nil, rbErr
	}
	if errors.Is(err, engine.ErrNotFound) {
		// Il budget sta in uno spazio riservato a cui chi chiede non arriva: la domanda passa a chi gestisce i budget.
		err = engine.InvalidCode("validation.finance.ask_hidden", "budget", "chi chiede i soldi non ha accesso al budget di questo lavoro: lo manda alla firma chi gestisce i budget")
	}
	return blockedBy(err)
}

// block lascia la domanda da inviare. Alla prima volta lo dice a chi gestisce i budget.
func (s *Service) block(ctx context.Context, tx pgx.Tx, a engine.Actor, row asksql.BudgetAsk, why Blocked) error {
	params, err := json.Marshal(why.Params)
	if err != nil {
		return err
	}
	if err := asksql.New(tx).BlockAsk(ctx, asksql.BlockAskParams{ID: row.ID, Code: why.Code, Params: params}); err != nil {
		return err
	}
	if src := s.sources[row.Origin]; src != nil {
		if err := src.Back(ctx, tx, a, row.SourceID, why); err != nil {
			return err
		}
	}
	if row.BlockedCode != nil {
		return nil
	}
	who, err := workmoney.Keepers(ctx, tx)
	if err != nil {
		return err
	}
	_, err = notify.EmitPayload(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: row.ElementID, ActorID: a.MemberID, Members: who},
		moneyNotice{Event: notify.MoneyAskedEvent, AmountCents: row.DeltaCents, AskedCents: row.DeltaCents, Note: row.Reason})
	return err
}

// prepare scrive la bozza: il budget in vigore più la differenza.
func (s *Service) prepare(ctx context.Context, tx pgx.Tx, a engine.Actor, row *asksql.BudgetAsk) error {
	q := asksql.New(tx)
	target, err := q.TargetBudget(ctx, asksql.TargetBudgetParams{ProjectID: row.ProjectID, Prefer: row.ElementID})
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return engine.InvalidCode("validation.finance.ask_no_approved", "budget", "il primo budget non è ancora approvato: i soldi in più si aggiungono lì, o dopo la firma")
	case err != nil:
		return err
	case target.Closed:
		return engine.InvalidCode("validation.finance.fiscal_year_closed", "fiscal_year_id", "l'esercizio è chiuso")
	}
	if _, err := q.DropStaleDraft(ctx, asksql.DropStaleDraftParams{ElementID: target.ElementID, FiscalYearID: target.FiscalYearID}); err != nil {
		return err
	}
	actor := preparing(a)
	el, err := s.eng.Get(ctx, tx, actor, target.ElementID)
	if err != nil {
		return err
	}
	b, err := s.fin.CreateFor(ctx, tx, actor, el, finance.BudgetInput{FiscalYearID: target.FiscalYearID, Kind: "revised", Note: row.Reason})
	if err != nil {
		return err
	}
	base := b.TotalCents + b.LaterCents
	total := base + row.DeltaCents
	switch {
	case total < 0:
		return engine.InvalidCode("validation.finance.ask_below_zero", "amount_cents", "non si può togliere più di quanto vale questo budget")
	case row.DeltaCents > 0:
		err = q.AddIncrease(ctx, asksql.AddIncreaseParams{ID: db.NewID(), BudgetID: b.ID, Cents: row.DeltaCents, Note: strings.TrimSpace(row.Reason)})
	default:
		part := shares.ByAmount(total, []int64{b.TotalCents, b.LaterCents})
		err = s.fin.ResizeDraft(ctx, tx, actor, target.ElementID, target.FiscalYearID, part[0], part[1])
	}
	if err != nil {
		return err
	}
	row.BudgetID, row.ElementID, row.BaseCents = &b.ID, target.ElementID, &base
	return q.SetAskBudget(ctx, asksql.SetAskBudgetParams{ID: row.ID, BudgetID: row.BudgetID, ElementID: row.ElementID, BaseCents: row.BaseCents})
}

// Send manda alla firma una domanda rimasta ferma, per chi gestisce i budget. Se non parte ancora dice perché.
func (s *Service) Send(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Answer, error) {
	row, err := s.toSend(ctx, tx, a, id)
	if err != nil {
		return nil, err
	}
	var out *Answer
	err = visibility.WithFullView(ctx, tx, func() error {
		out, err = s.send(ctx, tx, a, row.ID, a.MemberID != "" && a.MemberID == sqlval.Deref(row.AskedBy))
		return err
	})
	return out, err
}

// toSend legge e blocca una domanda ferma, se l'attore gestisce i budget.
func (s *Service) toSend(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (row asksql.BudgetAsk, err error) {
	if !finance.CanGovern(a) {
		return row, engine.ErrForbidden
	}
	row, err = asksql.New(tx).LockAsk(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, engine.ErrNotFound
	}
	if err == nil && row.Status != StatusToSend {
		err = engine.InvalidCode("validation.finance.ask_not_waiting", "status", "questa domanda di soldi non è più da inviare")
	}
	return row, err
}

// Answered è la risposta di chi gestisce i budget a una domanda che non manda alla firma.
type Answered struct {
	Note string `json:"note"`
	// Included: i soldi chiesti dal business sono già in un budget approvato.
	Included bool `json:"included,omitempty"`
}

// Close risponde a una domanda ferma senza mandarla alla firma: i soldi non si danno, o ci sono già. Dice com'è finita.
func (s *Service) Close(ctx context.Context, tx pgx.Tx, a engine.Actor, id string, in Answered) (string, error) {
	row, err := s.toSend(ctx, tx, a, id)
	if err != nil {
		return "", err
	}
	in.Note = strings.TrimSpace(in.Note)
	if in.Note == "" {
		return "", engine.Required("note", "scrivi perché: lo legge chi ha chiesto i soldi")
	}
	if len([]rune(in.Note)) > 2000 {
		return "", engine.TooLong("note", 2000, "testo troppo lungo (massimo 2000 caratteri)")
	}
	status, granted := StatusRejected, (*int64)(nil)
	if in.Included {
		// Una variazione cambia anche il piano: la approva chi firma i soldi, non chi prepara i budget.
		if row.Origin != OriginBusiness {
			return "", engine.InvalidValue("included", "una variazione si approva firmando il suo budget")
		}
		status, granted = StatusApproved, &row.DeltaCents
	}
	return status, visibility.WithFullView(ctx, tx, func() error {
		if err := s.finish(ctx, tx, a, row, status, granted, in.Note); err != nil {
			return err
		}
		return s.dropVersion(ctx, tx, a, row, in.Note)
	})
}
