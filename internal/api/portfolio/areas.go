package portfolio

import (
	"net/http"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/portfolio"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// areaMoney sono i soldi di un'area nel periodo. FreeCents è ciò che non è impegnato meno ciò che aspetta una firma, come nella
// pagina «Aree» della Finanza: negativo se l'area è oltre il suo budget.
type areaMoney struct {
	ID             string  `json:"id"`
	ParentID       *string `json:"parent_id"` // l'area che la contiene, se è nell'elenco
	UnitID         string  `json:"unit_id"`
	Label          string  `json:"label"`
	AllocatedCents int64   `json:"allocated_cents"`
	ApprovedCents  int64   `json:"approved_cents"`
	PendingCents   int64   `json:"pending_cents"`
	FreeCents      int64   `json:"free_cents"`
}

// unassignedMoney è la parte del budget dell'anno che nessuna area ha ricevuto; i lavori senza area ne usano una parte.
type unassignedMoney struct {
	AllocatedCents int64 `json:"allocated_cents"`
	FreeCents      int64 `json:"free_cents"`
}

type areasMoney struct {
	// Periods sono i periodi tra cui scegliere; PeriodID quello degli importi, vuoto se nessuna area ha ancora un budget.
	Periods    []portfolio.AreaPeriod `json:"periods"`
	PeriodID   string                 `json:"period_id"`
	Currency   string                 `json:"currency"`
	Items      []areaMoney            `json:"items"`
	Unassigned *unassignedMoney       `json:"unassigned"`
}

// SeeingAreas esegue fn con i budget delle aree visibili a chi governa il portafoglio, che li confronta con le richieste anche
// senza leggere la finanza. Fn deve restituire solo importi delle aree: costi e tariffe restano di chi ha finance.read.
func SeeingAreas(r *http.Request, p *auth.Principal, tx pgx.Tx, fn func() error) error {
	if !p.Can(rbac.PortfolioAdmin) {
		return fn()
	}
	return finance.WithFinance(r.Context(), tx, fn)
}

// getAreas restituisce il budget di ogni area: assegnato, approvato, in approvazione e libero. Senza period sceglie il periodo
// dell'esercizio che alimenta il portafoglio, o quello in corso. Lo legge chi governa il portafoglio o segue la finanza; finché
// la finanza non assegna un budget, l'elenco è vuoto.
func (s *Server) getAreas(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	period := r.URL.Query().Get("period")
	if period != "" && !engine.IsUUID(period) {
		shared.WriteProblem(w, r, http.StatusBadRequest, "request.invalid_param", "period deve essere l'identificativo di un periodo")
		return
	}
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*areasMoney, error) {
		if !p.Can(rbac.PortfolioAdmin) && !p.Can(rbac.FinanceRead) {
			return nil, engine.ErrForbidden
		}
		out := &areasMoney{}
		err := finance.WithFinance(r.Context(), tx, func() error {
			periods, first, err := portfolio.AreaPeriods(r.Context(), tx)
			if err != nil {
				return err
			}
			if period == "" {
				period = first
			}
			var tree []*finance.Node
			if period != "" {
				if tree, err = s.Finance.Tree(r.Context(), tx, shared.ActorOf(r, p), period); err != nil {
					return err
				}
			}
			out = areasOf(tree)
			out.Periods, out.PeriodID = periods, period
			return nil
		})
		if err != nil {
			return nil, err
		}
		out.Currency, err = finance.BaseCurrency(r.Context(), tx)
		return out, err
	})
}

// areasOf tiene dell'albero le sole aree, con i loro importi: né i lavori che ne usano i soldi né i loro titoli.
func areasOf(tree []*finance.Node) *areasMoney {
	out := &areasMoney{Items: []areaMoney{}}
	listed := map[string]bool{}
	var root *unassignedMoney
	for _, n := range tree { // il padre viene sempre prima dei figli
		free := n.ResidualCents - n.PendingCents
		if n.Kind == "root" {
			root = &unassignedMoney{AllocatedCents: n.AllocatedCents, FreeCents: free}
		}
		if n.Kind != "unit" || n.Archived || n.OrgUnitID == nil {
			continue
		}
		a := areaMoney{ID: n.ID, UnitID: *n.OrgUnitID, Label: n.Label, AllocatedCents: n.AllocatedCents, ApprovedCents: n.ApprovedCents,
			PendingCents: n.PendingCents, FreeCents: free}
		if n.ParentID != nil && listed[*n.ParentID] {
			a.ParentID = n.ParentID
		} else if root != nil {
			root.AllocatedCents -= n.AllocatedCents
			root.FreeCents -= free
		}
		listed[n.ID] = true
		out.Items = append(out.Items, a)
	}
	if root != nil && len(out.Items) > 0 && (root.AllocatedCents != 0 || root.FreeCents != 0) {
		out.Unassigned = root
	}
	return out
}
