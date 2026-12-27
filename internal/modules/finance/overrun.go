package finance

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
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

// overrunRoles: chi viene avvisato dello sforamento, tra i ruoli sull'elemento.
var overrunRoles = []string{"project_manager", "sponsor", "business_owner"}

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
// Se sì lo restituisce (chi registra lo legge subito) e avvisa una volta sola, per ogni importo approvato,
// project manager, sponsor e referente di business.
func (s *Service) noteOverrun(ctx context.Context, tx pgx.Tx, actor engine.Actor, elementID string) (*Overrun, error) {
	var out *Overrun
	err := withFinance(ctx, tx, func() error {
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
		if t.OverrunCents == nil {
			return nil
		}
		o := &Overrun{ElementID: ids[0], Currency: t.Currency, ApprovedCents: *t.ApprovedCents + t.ReturnedCents,
			ExposureCents: t.ActualCents + t.CommittedCents, OverCents: *t.OverrunCents}
		q := allocsql.New(tx)
		head, err := q.OverrunTitle(ctx, ids[0])
		if err != nil {
			return err
		}
		o.ElementKey, o.ElementTitle = head.Ref, head.Title
		out = o
		seen := map[string]bool{}
		var who []string
		for _, id := range ids {
			holders, _, err := engine.RoleHolders(ctx, tx, id, overrunRoles)
			if err != nil {
				return err
			}
			for _, h := range holders {
				if !seen[h] {
					seen[h] = true
					who = append(who, h)
				}
			}
		}
		if len(who) == 0 {
			return nil
		}
		// Una volta sola per persona e per importo approvato: una revisione del budget riapre l'avviso.
		fresh, err := q.OverrunFreshRecipients(ctx, allocsql.OverrunFreshRecipientsParams{Members: who, Kind: notify.KindBudget,
			ElementID: o.ElementID, ApprovedCents: strconv.FormatInt(o.ApprovedCents, 10)})
		if err != nil {
			return err
		}
		_, err = notify.EmitDirectPayload(ctx, tx, notify.KindBudget, fresh, overrunNotice{Event: "budget_overrun", ElementID: o.ElementID,
			Key: o.ElementKey, Title: o.ElementTitle, ApprovedCents: o.ApprovedCents, ExposureCents: o.ExposureCents, OverCents: o.OverCents})
		return err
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
