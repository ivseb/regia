package finance

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/budgetsql"
)

// Plafond dell'esercizio: tetto sul totale dei budget approvati, con o senza area. Il controllo per area
// (commitCheck) non vede i budget senza nodo: questo sì, perché somma tutti gli approvati dell'esercizio.

// ceilingCheck verifica che il budget (non previsione), sommato agli approvati correnti dell'esercizio, non superi
// il plafond. Senza plafond impostato non controlla nulla. Il budget approvato dello stesso elemento non conta: la
// nuova versione lo sostituisce. Chiamata all'invio e alla chiusura della catena di approvazione.
func (s *Service) ceilingCheck(ctx context.Context, tx pgx.Tx, budgetID string) error {
	return withFinance(ctx, tx, func() error {
		in, err := budgetsql.New(tx).CeilingInputs(ctx, budgetID)
		if err != nil {
			return err
		}
		env, kind, others, mine := in.EnvelopeCents, in.Kind, in.OthersCents, in.MineCents
		if env == nil || kind == "forecast" {
			return nil
		}
		if others+mine > *env {
			return engine.InvalidParams("validation.finance.budget_over_ceiling", "total", map[string]any{
				"budget": money(mine), "ceiling": money(*env), "approved": money(others), "available": money(max(*env-others, 0))},
				"il budget (%s) porta gli approvati dell'esercizio oltre il plafond di %s: già approvati %s, disponibili %s",
				money(mine), money(*env), money(others), money(max(*env-others, 0)))
		}
		return nil
	})
}

// UnassignedBudget è un budget approvato che non attinge da nessun nodo dell'albero.
type UnassignedBudget struct {
	ID           string `json:"id"`
	Kind         string `json:"kind"`
	Version      int    `json:"version"`
	ElementKey   string `json:"element_key"`
	ElementTitle string `json:"element_title"`
	// Restricted: il budget è di una richiesta riservata che chi guarda non vede.
	Restricted bool  `json:"restricted,omitempty"`
	TotalCents int64 `json:"total_cents"`
}

// YearTotals sono i numeri del plafond dell'esercizio, gli stessi di «Finanza»: approvati = tutti i budget approvati
// correnti dell'esercizio (non previsioni), con o senza area.
type YearTotals struct {
	FiscalYearID    string             `json:"fiscal_year_id"`
	EnvelopeCents   *int64             `json:"envelope_cents"`
	ApprovedCents   int64              `json:"approved_cents"`
	ResidualCents   *int64             `json:"residual_cents"`
	UnassignedCents int64              `json:"unassigned_cents"`
	Unassigned      []UnassignedBudget `json:"unassigned"`
}

// YearTotalsOf calcola i totali dell'esercizio con l'elenco dei budget approvati senza area.
func (s *Service) YearTotalsOf(ctx context.Context, tx pgx.Tx, fyID string) (*YearTotals, error) {
	out := &YearTotals{FiscalYearID: fyID, Unassigned: []UnassignedBudget{}}
	err := withFinance(ctx, tx, func() error {
		q := budgetsql.New(tx)
		env, err := q.YearEnvelope(ctx, fyID)
		if err != nil {
			return err
		}
		out.EnvelopeCents, out.ApprovedCents = env.EnvelopeCents, env.ApprovedCents
		if out.EnvelopeCents != nil {
			v := *out.EnvelopeCents - out.ApprovedCents
			out.ResidualCents = &v
		}
		rows, err := q.UnassignedBudgets(ctx, fyID)
		if err == nil {
			out.Unassigned = make([]UnassignedBudget, len(rows))
			for i, r := range rows {
				out.Unassigned[i] = UnassignedBudget{ID: r.ID, Kind: r.Kind, Version: int(r.Version), ElementKey: r.ElementKey,
					ElementTitle: r.ElementTitle, Restricted: r.Restricted, TotalCents: r.TotalCents}
			}
		}
		for _, u := range out.Unassigned {
			out.UnassignedCents += u.TotalCents
		}
		return err
	})
	if out.Unassigned == nil {
		out.Unassigned = []UnassignedBudget{}
	}
	return out, err
}

// unassignedInPeriod è la quota, nei mesi del periodo, dei budget approvati senza area (stesso filtro delle righe
// dell'albero): serve a far tornare l'impegnato della radice con il plafond dell'esercizio.
func (s *Service) unassignedInPeriod(ctx context.Context, tx pgx.Tx, fyID string, ps, pe time.Time) (int64, error) {
	var v int64
	err := withFinance(ctx, tx, func() error {
		var err error
		v, err = budgetsql.New(tx).UnassignedInPeriod(ctx, budgetsql.UnassignedInPeriodParams{FiscalYearID: fyID, PeriodStart: ps, PeriodEnd: pe})
		return err
	})
	return v, err
}
