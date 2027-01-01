package finance

import (
	"context"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/allocsql"
)

// Overrun dice che speso e impegnato superano il budget approvato di una richiesta o di un progetto.
type Overrun struct {
	ElementID    string `json:"element_id"`
	ElementKey   string `json:"element_key"`
	ElementTitle string `json:"element_title"`
	// Restricted: lo sforamento è di una richiesta riservata che chi registra il costo non vede.
	Restricted    bool   `json:"restricted,omitempty"`
	Currency      string `json:"currency"`
	ApprovedCents int64  `json:"approved_cents"`
	ExposureCents int64  `json:"exposure_cents"` // speso + impegnato
	OverCents     int64  `json:"over_cents"`
}

// overrunNotice è il contenuto dell'avviso di sforamento: le chiavi sono quelle lette dal catalogo delle notifiche.
type overrunNotice struct {
	Event         string `json:"event"`
	ElementID     string `json:"element_id"`
	Key           string `json:"key"`
	Title         string `json:"title"`
	ApprovedCents int64  `json:"approved_cents"`
	ExposureCents int64  `json:"exposure_cents"`
	OverCents     int64  `json:"over_cents"`
}

// budgetScope trova a chi appartiene il costo di un elemento: il progetto sopra di lui con le sue richieste,
// oppure il primo elemento, risalendo, che ha un budget approvato. Il primo id è quello a cui si riferisce l'avviso.
func (s *Service) budgetScope(ctx context.Context, tx pgx.Tx, elementID string) ([]string, error) {
	q := allocsql.New(tx)
	chain, err := q.BudgetScopeChain(ctx, elementID)
	if err != nil {
		return nil, err
	}
	var project, budgeted string
	for _, r := range chain {
		if project == "" {
			if r.IsProject {
				project = r.ID
			} else if r.OfProject != "" {
				project = r.OfProject
			}
		}
		if budgeted == "" && r.HasBudget {
			budgeted = r.ID
		}
	}
	if project != "" {
		reqs, err := q.ProjectRequestIDs(ctx, project)
		if err != nil {
			return nil, err
		}
		return append([]string{project}, reqs...), nil
	}
	if budgeted != "" {
		return []string{budgeted}, nil
	}
	return nil, nil
}

// noteOverrun controlla, dopo una voce di costo sull'elemento, se speso e impegnato superano il budget approvato.
// Se sì lo restituisce (chi registra lo legge subito) e avvisa una volta sola, per ogni importo approvato, chi segue il
// lavoro e chi gestisce i budget. Prima di arrivarci avvisa alle percentuali scelte dall'organizzazione.
func (s *Service) noteOverrun(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (*Overrun, error) {
	var out *Overrun
	err := WithFinance(ctx, tx, func() error {
		ids, err := s.budgetScope(ctx, tx, elementID)
		if err != nil || len(ids) == 0 {
			return err
		}
		st, err := GetSettings(ctx, tx)
		if err != nil {
			return err
		}
		totals, err := s.totalsOf(ctx, tx, actor, st, map[string][]string{ids[0]: ids[1:]})
		if err != nil {
			return err
		}
		t := totals[ids[0]]
		if s.OnSpend != nil {
			if err := s.OnSpend(ctx, tx, ids, t); err != nil {
				return err
			}
		}
		if t.ApprovedCents == nil || *t.ApprovedCents <= 0 {
			return nil
		}
		who, err := HoldersOf(ctx, tx, ids, spendRoles)
		if err != nil {
			return err
		}
		sp := spending{element: ids[0], approved: *t.ApprovedCents + t.ReturnedCents, exposure: t.ActualCents + t.CommittedCents}
		if sp.key, sp.title, err = elementName(ctx, tx, ids[0]); err != nil {
			return err
		}
		if t.OverrunCents == nil {
			return sp.noteThreshold(ctx, tx, who, st.AlertThresholds)
		}
		out = &Overrun{ElementID: ids[0], ElementKey: sp.key, ElementTitle: sp.title, Currency: t.Currency, ApprovedCents: sp.approved,
			ExposureCents: sp.exposure, OverCents: *t.OverrunCents}
		if err := s.tellOverrun(ctx, tx, actor, who, out); err != nil {
			return err
		}
		return sp.noteThreshold(ctx, tx, who, over100(st.AlertThresholds))
	})
	if err != nil || out == nil {
		return out, err
	}
	// L'avviso è già partito con il nome; a chi registra il costo si dice di chi è solo se può vederlo.
	ok, err := allocsql.New(tx).ElementVisible(ctx, out.ElementID)
	if err != nil {
		return nil, err
	}
	if !ok {
		out.ElementID, out.ElementKey, out.ElementTitle, out.Restricted = "", "", "", true
	}
	return out, nil
}

// HoldersOf raccoglie, senza ripetizioni, chi ha uno dei ruoli su uno degli elementi.
func HoldersOf(ctx context.Context, tx pgx.Tx, ids, roles []string) ([]string, error) {
	var who []string
	for _, id := range ids {
		holders, _, err := engine.RoleHolders(ctx, tx, id, roles)
		if err != nil {
			return nil, err
		}
		for _, h := range holders {
			if !slices.Contains(who, h) {
				who = append(who, h)
			}
		}
	}
	return who, nil
}
