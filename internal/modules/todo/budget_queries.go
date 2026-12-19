package todo

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/engine/notify"
	"regia/internal/modules/demand"
	"regia/internal/platform/rbac"
)

// Gli eventi e i tempi della richiesta «Chiedi il budget alla finanza».
const (
	BudgetAskEvent = "budget_requested"
	BudgetAskAgain = 24 * time.Hour
	// BudgetKind: la voce di «Da fare» per chi prepara il budget.
	BudgetKind = "budget"
)

// BudgetAskedRecently dice se per l'elemento è già partita una richiesta di budget nell'ultimo periodo.
func BudgetAskedRecently(ctx context.Context, tx pgx.Tx, elementID string) (bool, error) {
	var already bool
	err := tx.QueryRow(ctx, `select exists (select 1 from notifications where element_id = $1 and kind = $2
		and payload->>'event' = $3 and created_at > now() - make_interval(secs => $4))`,
		elementID, notify.KindBudget, BudgetAskEvent, BudgetAskAgain.Seconds()).Scan(&already)
	return already, err
}

// BudgetPreparers: chi prepara i budget, cioè chi ha finance.write di suo (direttamente o con un
// gruppo); se nessuno, chi amministra l'organizzazione.
func BudgetPreparers(ctx context.Context, tx pgx.Tx) ([]string, error) {
	for _, perm := range []string{rbac.FinanceWrite, rbac.All} {
		rows, err := tx.Query(ctx, `select distinct m.id::text from members m
			where m.status = 'active' and exists (
				select 1 from role_assignments ra join roles ro on ro.tenant_id = ra.tenant_id and ro.id = ra.role_id
				where ra.space_id is null and ra.element_id is null and ra.unit_id is null and ra.discovery_id is null and ra.config_kind is null and assignment_held(ra.member_id, ra.group_id, ra.holder_unit_id, m.id)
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

// BudgetAsks: le richieste di budget arrivate all'attore, finché il budget non è inviato in
// approvazione o approvato. Una voce per elemento, con chi l'ha chiesto e da quando.
func BudgetAsks(ctx context.Context, tx pgx.Tx, actor engine.Actor) ([]Item, error) {
	if actor.MemberID == "" {
		return nil, nil
	}
	rows, err := tx.Query(ctx, `select distinct on (e.id) e.id::text, e.ref, e.title, coalesce(o.name, ''),
		coalesce(m.display_name, ''), n.created_at
		from notifications n
		join elements e on e.tenant_id = n.tenant_id and e.id = n.element_id and e.deleted_at is null and e.resolved_at is null
			and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join members m on m.tenant_id = n.tenant_id and m.id = n.actor_id
		where n.member_id = $1 and n.kind = $2 and n.payload->>'event' = $3
		order by e.id, n.created_at desc
		limit 200`, actor.MemberID, notify.KindBudget, BudgetAskEvent)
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
	var out []Item
	for _, a := range asks {
		st, err := demand.BudgetStateOf(ctx, tx, a.id)
		if err != nil {
			return nil, err
		}
		if st.Approved || st.State == demand.BudgetSubmitted {
			continue
		}
		outcome, err := LastBudgetOutcome(ctx, tx, a.id)
		if err != nil {
			return nil, err
		}
		note, show := BudgetAskNote(st.State, outcome)
		if !show {
			continue
		}
		at := a.at
		out = append(out, Item{Kind: BudgetKind, ID: a.id, Key: a.key, Title: a.title, State: a.state, By: a.by, Since: &at, Note: note})
	}
	return out, nil
}

// BudgetAskNote decide se «Budget da preparare» resta in «Da fare» e con quale nota, secondo come
// si è chiusa l'ultima richiesta di approvazione del budget in bozza: respinto non è più da
// preparare (la decisione c'è stata), rinviato resta e lo dice, ritirato o mai inviato resta
// com'era.
func BudgetAskNote(state, outcome string) (note string, show bool) {
	switch outcome {
	case "rejected":
		return "", false
	case "deferred":
		return "deferred", true
	}
	return state, true
}

// LastBudgetOutcome: come si è chiusa l'ultima richiesta di approvazione dell'ultimo budget (non
// forecast) della richiesta, se quel budget è tornato in bozza: rejected | deferred | withdrawn,
// vuoto altrimenti. Stessa regola di Budget.LastOutcome nella finanza.
func LastBudgetOutcome(ctx context.Context, tx pgx.Tx, elementID string) (string, error) {
	var out string
	err := tx.QueryRow(ctx, `select coalesce(case when b.status = 'draft' then
			case ar.status when 'rejected' then 'rejected' when 'deferred' then 'deferred' when 'cancelled' then 'withdrawn' end end, '')
		from budgets b left join approval_requests ar on ar.tenant_id = b.tenant_id and ar.id = b.approval_request_id
		where b.element_id = $1 and b.kind <> 'forecast' and b.status <> 'superseded'
		order by b.version desc, b.created_at desc limit 1`, elementID).Scan(&out)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return out, err
}
