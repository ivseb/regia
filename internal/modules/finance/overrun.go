package finance

import (
	"context"
	"strconv"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
)

// Overrun dice che speso e impegnato superano il budget approvato di una richiesta o di un progetto
// (simulazione Voltaria, B2: prima lo sforamento non lasciava alcun segnale).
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

// overrunRoles: chi viene avvisato dello sforamento, tra i ruoli sull'elemento.
var overrunRoles = []string{"project_manager", "sponsor", "business_owner"}

// budgetScope trova a chi appartiene il costo di un elemento: il progetto sopra di lui con le sue richieste,
// oppure il primo elemento, risalendo, che ha un budget approvato. Il primo id è quello a cui si riferisce l'avviso.
func (s *Service) budgetScope(ctx context.Context, tx pgx.Tx, elementID string) ([]string, error) {
	rows, err := tx.Query(ctx, `with recursive up(id, parent_id, depth) as (
			select e.id, e.parent_id, 0 from elements e where e.id::text = $1
			union
			select e.id, e.parent_id, u.depth + 1 from up u
			left join ext_impact x on x.element_id = u.id
			join elements e on e.id = u.parent_id or e.id = x.request_id
			where u.depth < 30)
		select u.id::text,
		       coalesce((select pr.project_id::text from project_requests pr where pr.request_id = u.id), ''),
		       exists (select 1 from ext_project p where p.element_id = u.id),
		       exists (select 1 from budgets b where b.element_id = u.id and b.status = 'approved' and b.kind <> 'forecast')
		from up u order by u.depth`, elementID)
	if err != nil {
		return nil, err
	}
	var project, budgeted string
	var id, ofProject string
	var isProject, hasBudget bool
	if _, err := pgx.ForEachRow(rows, []any{&id, &ofProject, &isProject, &hasBudget}, func() error {
		if project == "" {
			if isProject {
				project = id
			} else if ofProject != "" {
				project = ofProject
			}
		}
		if budgeted == "" && hasBudget {
			budgeted = id
		}
		return nil
	}); err != nil {
		return nil, err
	}
	if project != "" {
		rows, err := tx.Query(ctx, "select request_id::text from project_requests where project_id::text = $1 order by created_at", project)
		if err != nil {
			return nil, err
		}
		reqs, err := pgx.CollectRows(rows, pgx.RowTo[string])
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
		t, err := s.totalsOf(ctx, tx, actor, st, ids)
		if err != nil {
			return err
		}
		if t.OverrunCents == nil {
			return nil
		}
		o := &Overrun{ElementID: ids[0], Currency: t.Currency, ApprovedCents: *t.ApprovedCents,
			ExposureCents: t.ActualCents + t.CommittedCents, OverCents: *t.OverrunCents}
		if err := tx.QueryRow(ctx, "select coalesce(ref, ''), title from elements where id::text = $1", ids[0]).Scan(&o.ElementKey, &o.ElementTitle); err != nil {
			return err
		}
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
		rows, err := tx.Query(ctx, `select m::text from unnest($1::uuid[]) m
			where not exists (select 1 from notifications x where x.member_id = m and x.kind = $2
				and x.payload->>'event' = 'budget_overrun' and x.payload->>'element_id' = $3 and x.payload->>'approved_cents' = $4)
			  and conf_can_see((select e.confidential_root_id from elements e where e.id::text = $3), m)`,
			who, notify.KindBudget, o.ElementID, strconv.FormatInt(o.ApprovedCents, 10))
		if err != nil {
			return err
		}
		fresh, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return err
		}
		_, err = notify.EmitDirect(ctx, tx, notify.KindBudget, fresh, map[string]any{"event": "budget_overrun", "element_id": o.ElementID,
			"key": o.ElementKey, "title": o.ElementTitle, "approved_cents": o.ApprovedCents, "exposure_cents": o.ExposureCents, "over_cents": o.OverCents})
		return err
	})
	if err != nil || out == nil {
		return out, err
	}
	// L'avviso è già partito con il nome; a chi registra il costo si dice di chi è solo se può vederlo.
	var ok bool
	if err := tx.QueryRow(ctx, "select "+engine.ConfOK("e")+" from elements e where e.id::text = $1", out.ElementID).Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		out.ElementID, out.ElementKey, out.ElementTitle, out.Restricted = "", "", "", true
	}
	return out, nil
}
