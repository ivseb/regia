package finance

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/budgetsql"
	"regia/internal/platform/sqlval"
)

// Una campagna approvata tutta insieme ha già deciso i budget di chi è dentro: quelli in bozza si approvano subito, e quelli
// scritti dopo anche, finché stanno in ciò che si è deciso. Chi chiede di più segue le regole di tutti.

// CampaignAmount è quanto una campagna approvata dà a una richiesta; Note dice da quale decisione viene.
type CampaignAmount struct {
	ElementID, FiscalYearID string
	FundID                  string // i soldi in gara erano di questo fondo; vuoto = tutto il budget dell'anno
	AmountCents, LaterCents int64
	Note                    string
	ApprovedBy              string
}

func (a CampaignAmount) covers(cents, later int64) bool {
	return cents <= a.AmountCents && later <= a.LaterCents
}

// ApproveInCampaign approva il budget di una richiesta dentro una campagna appena approvata: la bozza scende all'importo deciso,
// la versione che aspettava una firma si chiude. Un errore di validazione dice che cosa manca.
func (s *Service) ApproveInCampaign(ctx context.Context, tx pgx.Tx, actor engine.Actor, in CampaignAmount) error {
	q := budgetsql.New(tx)
	row, err := q.RequestBudget(ctx, budgetsql.RequestBudgetParams{ElementID: in.ElementID, FiscalYearID: in.FiscalYearID})
	if errors.Is(err, pgx.ErrNoRows) {
		return engine.InvalidCode("validation.finance.campaign_no_budget", "budget", "il suo budget non è ancora scritto")
	}
	if err != nil || row.Status == "approved" {
		return err
	}
	b, err := s.bareBudget(ctx, tx, row.ID)
	if err != nil {
		return err
	}
	if row.Status == "submitted" {
		if !in.covers(b.TotalCents, b.LaterCents) {
			return engine.InvalidCode("validation.finance.campaign_over", "budget", "il suo budget, già in approvazione, chiede più di quanto deciso: aspetta la sua firma")
		}
		return s.ap.CoverRequest(ctx, tx, actor, row.ApprovalRequestID, in.Note)
	}
	if len(b.Lines) == 0 {
		return engine.InvalidCode("validation.finance.campaign_no_budget", "budget", "il suo budget non è ancora scritto")
	}
	if !in.covers(b.TotalCents, b.LaterCents) {
		if err := s.ResizeDraft(ctx, tx, actor, in.ElementID, in.FiscalYearID, min(b.TotalCents, in.AmountCents), min(b.LaterCents, in.LaterCents)); err != nil {
			return err
		}
		if b, err = s.bareBudget(ctx, tx, row.ID); err != nil {
			return err
		}
	}
	// Chi decide la campagna può non seguire la finanza: le aree e i fondi si leggono comunque, per non approvare fuori dai tetti.
	return WithFinance(ctx, tx, func() error { return s.approveDraftInCampaign(ctx, tx, actor, q, b, in) })
}

func (s *Service) approveDraftInCampaign(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *budgetsql.Queries, b *Budget, in CampaignAmount) error {
	if b.AllocationID == nil {
		declined, err := q.AllocationDeclined(ctx, b.ID)
		if err != nil {
			return err
		}
		if err := s.autoLinkProposedAllocation(ctx, tx, q, b, declined); err != nil {
			return err
		}
	}
	if ok, err := paidBy(ctx, tx, b.ID, in.FundID); err != nil {
		return err
	} else if !ok {
		return engine.InvalidCode("validation.finance.campaign_other_payer", "budget", "il suo budget non lo paga il fondo della campagna: si firma per conto suo")
	}
	if err := s.checkBudgetFits(ctx, tx, b); err != nil {
		return err
	}
	return s.approveDecided(ctx, tx, actor, q, b.ID, in)
}

// approveDecided approva una versione su cui la campagna ha già deciso, e lo scrive.
func (s *Service) approveDecided(ctx context.Context, tx pgx.Tx, actor engine.Actor, q *budgetsql.Queries, id string, in CampaignAmount) error {
	if err := q.MarkBudgetSubmitting(ctx, id); err != nil {
		return err
	}
	if err := s.approve(ctx, tx, actor, id); err != nil {
		return err
	}
	if err := q.SetBudgetDecidedBy(ctx, budgetsql.SetBudgetDecidedByParams{ID: id, Note: &in.Note, ApprovedBy: sqlval.OptionalString(in.ApprovedBy)}); err != nil {
		return err
	}
	_, err := s.decidedAsk(ctx, tx, actor, id, "approved", in.Note)
	return err
}

// campaignCovers è la decisione della campagna approvata che vale anche per questa bozza; nil se va firmata.
func (s *Service) campaignCovers(ctx context.Context, tx pgx.Tx, b *Budget) (*CampaignAmount, error) {
	d, err := s.decided(ctx, tx, b.Kind, "draft", b.ElementID, b.FiscalYearID)
	if err != nil || d == nil || !d.Approved || !d.Inside {
		return nil, err
	}
	in := &CampaignAmount{ElementID: b.ElementID, FiscalYearID: b.FiscalYearID, FundID: d.FundID, AmountCents: d.AmountCents, LaterCents: d.LaterCents,
		Note: d.ApprovedNote, ApprovedBy: d.ApprovedBy}
	if !in.covers(b.TotalCents, b.LaterCents) {
		return nil, nil
	}
	if ok, err := paidBy(ctx, tx, b.ID, in.FundID); err != nil || !ok {
		return nil, err
	}
	return in, nil
}

// paidBy dice se il budget lo paga quel fondo; senza un fondo indicato va bene chiunque.
func paidBy(ctx context.Context, tx pgx.Tx, budgetID, fundID string) (bool, error) {
	if fundID == "" {
		return true, nil
	}
	fund, err := budgetsql.New(tx).BudgetFund(ctx, budgetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return fund.ID == fundID, err
}

// bareBudget legge una versione senza chiedersi chi guarda: serve a chi applica una decisione già presa.
func (s *Service) bareBudget(ctx context.Context, tx pgx.Tx, id string) (*Budget, error) {
	row, err := budgetsql.New(tx).GetBudget(ctx, budgetsql.GetBudgetParams{Masked: false, BudgetID: id})
	if err != nil {
		return nil, err
	}
	b := budgetFromRow(row)
	b.Lines, err = lines(ctx, tx, b.ID)
	return &b, err
}
