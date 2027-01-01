package finance

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
)

// DecisionBasis è ciò che serve a chi firma un budget oltre alle righe: se i soldi bastano al lavoro, non solo se ci sono.
type DecisionBasis struct {
	// AmountCents è quanto si firma, anni dopo compresi; se chi decide ha indicato un importo più basso, quello.
	AmountCents int64           `json:"amount_cents"`
	Estimate    *EstimateBehind `json:"estimate,omitempty"`
	// Objection: chi conosce il lavoro propone un'altra stima, o dice che questi soldi non bastano.
	Objection *Objection `json:"objection,omitempty"`
	// SpentCents e OrderedCents: quanto il lavoro ha già speso e ordinato.
	SpentCents   int64       `json:"spent_cents,omitempty"`
	OrderedCents int64       `json:"ordered_cents,omitempty"`
	Payer        *PayerMoney `json:"payer,omitempty"`
}

// EstimateBehind è la stima accanto all'importo da firmare.
type EstimateBehind struct {
	LowCents   *int64 `json:"estimate_low_cents"`
	HighCents  *int64 `json:"estimate_high_cents"`
	Check      string `json:"estimate_check,omitempty"`
	VerifiedBy string `json:"verified_by,omitempty"`
	BelowMin   bool   `json:"below_min"`

	Objection *Objection `json:"-"`
}

// Objection è la stima proposta da chi conosce il lavoro; Same: conferma quella che c'è, sono i soldi a non bastare.
type Objection struct {
	By         string `json:"by"`
	LowCents   *int64 `json:"low_cents"`
	HighCents  int64  `json:"high_cents"`
	Reason     string `json:"reason"`
	Same       bool   `json:"same,omitempty"`
	Declined   string `json:"declined,omitempty"`
	DeclinedBy string `json:"declined_by,omitempty"`
}

// PayerMoney dice se chi paga ha i soldi: FreeCents è quanto gli resta prima di questa firma, NeedCents quanto ne prende
// (per una versione successiva, solo ciò che si aggiunge), PendingCents quanto aspettano gli altri.
type PayerMoney struct {
	Name         string `json:"name"`
	FreeCents    int64  `json:"free_cents"`
	NeedCents    int64  `json:"need_cents"`
	PendingCents int64  `json:"pending_cents"`
}

// decisionBasis vale finché il budget aspetta una firma: dopo direbbe cose che nessuno aveva davanti.
func (s *Service) decisionBasis(ctx context.Context, tx pgx.Tx, actor engine.Actor, b, previous *Budget) (*DecisionBasis, error) {
	if b.Status != "submitted" || b.Kind == "forecast" {
		return nil, nil
	}
	out := &DecisionBasis{AmountCents: b.TotalCents + b.LaterCents}
	if b.ApprovedTargetCents != nil {
		out.AmountCents = *b.ApprovedTargetCents
	}
	var err error
	if s.EstimateBehind != nil {
		if out.Estimate, err = s.EstimateBehind(ctx, tx, b.ElementID, out.AmountCents); err != nil {
			return nil, err
		}
		if out.Estimate != nil {
			out.Objection = out.Estimate.Objection
		}
	}
	if err := WithFinance(ctx, tx, func() error { return s.spentSoFar(ctx, tx, actor, b.ElementID, out) }); err != nil {
		return nil, err
	}
	out.Payer, err = s.payerMoney(ctx, tx, actor, b, previous)
	return out, err
}

func (s *Service) spentSoFar(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string, out *DecisionBasis) error {
	work, err := allocsql.New(tx).WorkElements(ctx, elementID)
	if err != nil {
		return err
	}
	st, err := GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	totals, err := s.totalsOf(ctx, tx, actor, st, map[string][]string{elementID: work})
	if err != nil {
		return err
	}
	out.SpentCents, out.OrderedCents = totals[elementID].ActualCents, totals[elementID].CommittedCents
	return nil
}

// payerMoney: i soldi di chi paga li legge solo chi sta decidendo, come in AllocationForDecision.
func (s *Service) payerMoney(ctx context.Context, tx pgx.Tx, actor engine.Actor, b, previous *Budget) (*PayerMoney, error) {
	alloc, err := s.AllocationForDecision(ctx, tx, actor, b.ID)
	if err != nil || alloc == nil || b.AllocationID == nil {
		return nil, err
	}
	out := &PayerMoney{Name: b.Payer, PendingCents: alloc.Pending}
	err = WithFinance(ctx, tx, func() error {
		room, err := s.payerRoom(ctx, tx, b.ID, *b.AllocationID)
		if err != nil {
			return err
		}
		if out.Name == "" {
			out.Name = room.label
		}
		// La versione in vigore ha già preso la sua parte: resta da trovare solo la differenza.
		taken := int64(0)
		if previous != nil && previous.Status == "approved" && previous.FiscalYearID == b.FiscalYearID {
			taken = min(previous.EffectiveCents, room.mine)
		}
		out.FreeCents, out.NeedCents = room.allocated-room.others-taken, room.mine-taken
		return nil
	})
	return out, err
}
