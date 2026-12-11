package finance

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Plafond dell'esercizio: tetto sul totale dei budget approvati, con o senza area. Il controllo per area
// (commitCheck) non vede i budget senza nodo: questo sì, perché somma tutti gli approvati dell'esercizio.

// ceilingCheck verifica che il budget (non previsione), sommato agli approvati correnti dell'esercizio, non superi
// il plafond. Senza plafond impostato non controlla nulla. Il budget approvato dello stesso elemento non conta: la
// nuova versione lo sostituisce. Chiamata all'invio e alla chiusura della catena di approvazione.
func (s *Service) ceilingCheck(ctx context.Context, tx pgx.Tx, budgetID string) error {
	return withFinance(ctx, tx, func() error {
		var env *int64
		var kind string
		var others, mine int64
		if err := tx.QueryRow(ctx, `select f.envelope_cents, b.kind,
			coalesce((select sum(l.amount_cents) from budgets x join budget_lines l on l.tenant_id = x.tenant_id and l.budget_id = x.id
			          where x.fiscal_year_id = b.fiscal_year_id and x.status = 'approved' and x.kind <> 'forecast'
			            and x.id <> b.id and x.element_id <> b.element_id), 0),
			coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)
			from budgets b join fiscal_years f on f.tenant_id = b.tenant_id and f.id = b.fiscal_year_id
			where b.id::text = $1`, budgetID).Scan(&env, &kind, &others, &mine); err != nil {
			return err
		}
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
		if err := tx.QueryRow(ctx, `select f.envelope_cents,
			coalesce((select sum(l.amount_cents) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
			          where b.fiscal_year_id = f.id and b.status = 'approved' and b.kind <> 'forecast'), 0)
			from fiscal_years f where f.id::text = $1`, fyID).Scan(&out.EnvelopeCents, &out.ApprovedCents); err != nil {
			return err
		}
		if out.EnvelopeCents != nil {
			v := *out.EnvelopeCents - out.ApprovedCents
			out.ResidualCents = &v
		}
		rows, err := tx.Query(ctx, `select b.id::text, b.kind, b.version, `+engine.ConfText("e", "coalesce(e.ref, '')")+`, `+engine.ConfText("e", "coalesce(e.title, '')")+`, not `+engine.ConfOK("e")+`,
				coalesce((select sum(l.amount_cents) from budget_lines l where l.budget_id = b.id), 0)
			from budgets b left join elements e on e.tenant_id = b.tenant_id and e.id = b.element_id
			where b.fiscal_year_id::text = $1 and b.status = 'approved' and b.kind <> 'forecast' and b.allocation_id is null
			order by 7 desc, b.id`, fyID)
		if err != nil {
			return err
		}
		out.Unassigned, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (UnassignedBudget, error) {
			var u UnassignedBudget
			err := r.Scan(&u.ID, &u.Kind, &u.Version, &u.ElementKey, &u.ElementTitle, &u.Restricted, &u.TotalCents)
			return u, err
		})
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
		return tx.QueryRow(ctx, `select coalesce(sum(`+effLine+`), 0) from budgets b
			join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
			where b.fiscal_year_id::text = $1 and b.status = 'approved' and b.kind <> 'forecast' and b.allocation_id is null
			  and (l.period is null or (l.period >= date_trunc('month', $2::date)::date and l.period <= $3))`, fyID, ps, pe).Scan(&v)
	})
	return v, err
}
