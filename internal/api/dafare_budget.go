package api

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// «Chiedi il budget alla finanza» (verifica di usabilità). La richiesta ferma per il budget diceva
// «preparalo in Finanza», ma chi non ha finance.read (per esempio il demand manager) non apre la
// finanza: la finanza non riceveva niente e la richiesta non compariva nel «Da fare» di nessuno.
//
// Ora chi non apre la finanza ha il pulsante «Chiedi il budget alla finanza»: il clic avvisa chi ha
// finance.write (o, se nessuno ce l'ha, chi amministra l'organizzazione) e mette nel loro «Da fare»
// la voce «Budget da preparare», finché il budget non è inviato in approvazione o approvato. Una
// seconda richiesta nello stesso giorno non avvisa di nuovo.
//
//	POST /api/v1/elements/{ref}/budget-ask   → {sent, already}

const (
	budgetAskEvent = "budget_requested"
	budgetAskAgain = 24 * time.Hour
	// todoBudget: la voce di «Da fare» per chi prepara il budget.
	todoBudget = "budget"
)

type budgetAskOut struct {
	// Sent: quante persone sono state avvisate; Already: la richiesta era già partita da poco.
	Sent    int  `json:"sent"`
	Already bool `json:"already"`
}

func (s *Server) askBudget(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	tenantJSON(s, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (budgetAskOut, error) {
		return s.budgetAsk(r.Context(), tx, actorOf(r, p), r.PathValue("ref"))
	})
}

func (s *Server) budgetAsk(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (budgetAskOut, error) {
	var out budgetAskOut
	if actor.MemberID == "" {
		return out, engine.ErrForbidden
	}
	el, err := s.eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return out, err
	}
	st, err := demand.BudgetStateOf(ctx, tx, el.ID)
	if err != nil {
		return out, err
	}
	if st.Approved {
		return out, engine.InvalidCode("validation.budget.ask_approved", "budget", "il budget è già approvato")
	}
	if err := tx.QueryRow(ctx, `select exists (select 1 from notifications where element_id = $1 and kind = $2
		and payload->>'event' = $3 and created_at > now() - make_interval(secs => $4))`,
		el.ID, notify.KindBudget, budgetAskEvent, budgetAskAgain.Seconds()).Scan(&out.Already); err != nil {
		return out, err
	}
	if out.Already {
		return out, nil
	}
	who, err := budgetPreparers(ctx, tx)
	if err != nil {
		return out, err
	}
	sent, err := notify.Emit(ctx, tx, notify.Notice{Kind: notify.KindBudget, ElementID: el.ID, ActorID: actor.MemberID, Members: who,
		Payload: map[string]any{"event": budgetAskEvent, "title": el.Title}})
	out.Sent = len(sent)
	return out, err
}

// budgetPreparers: chi prepara i budget, cioè chi ha finance.write di suo (direttamente o con un
// gruppo); se nessuno, chi amministra l'organizzazione.
func budgetPreparers(ctx context.Context, tx pgx.Tx) ([]string, error) {
	for _, perm := range []string{rbac.FinanceWrite, rbac.All} {
		rows, err := tx.Query(ctx, `select distinct m.id::text from members m
			where m.status = 'active' and exists (
				select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
				where ra.space_id is null and (ra.member_id = m.id or ra.group_id in (select member_groups(m.id)))
				  and $1 = any(ro.permissions))`, perm)
		if err != nil {
			return nil, err
		}
		ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil || len(ids) > 0 {
			return ids, err
		}
	}
	return nil, nil
}

// todoBudgetAsks: le richieste di budget arrivate all'attore, finché il budget non è inviato in
// approvazione o approvato. Una voce per elemento, con chi l'ha chiesto e da quando.
func (s *Server) todoBudgetAsks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]todoItem, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select distinct on (e.id) e.id::text, sp.key || '-' || e.number, e.title, coalesce(o.name, ''),
		coalesce(m.display_name, ''), n.created_at
		from notifications n
		join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id and e.deleted_at is null and e.resolved_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join members m on m.tenant_id = n.tenant_id and m.id = n.actor_id
		where n.member_id = $1 and n.kind = $2 and n.payload->>'event' = $3
		order by e.id, n.created_at desc
		limit 200`, actor.MemberID, notify.KindBudget, budgetAskEvent)
	if err != nil {
		return nil, err
	}
	type ask struct {
		id, key, title, state, by string
		at                        time.Time
	}
	asks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ask, error) {
		var a ask
		return a, r.Scan(&a.id, &a.key, &a.title, &a.state, &a.by, &a.at)
	})
	if err != nil {
		return nil, err
	}
	var out []todoItem
	for _, a := range asks {
		st, err := demand.BudgetStateOf(ctx, tx, a.id)
		if err != nil {
			return nil, err
		}
		if st.Approved || st.State == demand.BudgetSubmitted {
			continue
		}
		at := a.at
		out = append(out, todoItem{Kind: todoBudget, ID: a.id, Key: a.key, Title: a.title, State: a.state, By: a.by, Since: &at, Note: st.State})
	}
	return out, nil
}
