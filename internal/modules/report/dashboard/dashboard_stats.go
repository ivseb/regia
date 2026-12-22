package dashboard

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/report/core"
	"regia/internal/modules/report/status"
)

func (s *Service) phases(ctx context.Context, tx pgx.Tx, d *Dashboard, reqCTE string, args []any, q func(string) string) error {
	t, err := engine.LoadType(ctx, tx, core.RequestType)
	if err != nil {
		return err
	}
	by := map[string]*phaseAcc{}
	get := func(name string) *phaseAcc {
		if by[name] == nil {
			by[name] = &phaseAcc{}
		}
		return by[name]
	}
	if err := phaseCounts(ctx, tx, reqCTE, args, get); err != nil {
		return err
	}
	if err := phaseStays(ctx, tx, reqCTE, args, get); err != nil {
		return err
	}
	d.Phases = []PhaseStat{}
	for _, st := range t.States {
		a := get(st.Name)
		d.Phases = append(d.Phases, PhaseStat{Name: st.Name, Category: st.Category, OffPath: st.OffPath, Count: a.count,
			Query: q("fase: " + core.Quote(st.Name)), AvgDays: a.avg, Stays: a.stays, WaitDays: a.wait, Median: a.median, P90: a.p90, Reentries: a.reentries})
	}
	return nil
}

// phaseAcc accumula, per fase, i numeri letti da due query diverse.
type phaseAcc struct {
	count, stays           int
	avg, wait, median, p90 *float64
	reentries              int
}

// phaseCounts conta le richieste per fase e da quanto si trovano lì (ultimo cambio di fase o creazione).
func phaseCounts(ctx context.Context, tx pgx.Tx, reqCTE string, args []any, get func(string) *phaseAcc) error {
	// Quante per fase e da quanto si trovano lì (ultimo cambio di fase o creazione).
	rows, err := tx.Query(ctx, reqCTE+`
		select o.name, count(*),
		       avg(extract(epoch from (now() - coalesce(
		           (select max(a.created_at) from activities a where a.element_id = req.id and a.kind = 'state'), req.created_at))) / 86400)
		         filter (where req.resolved_at is null)
		from req join options o on o.tenant_id = app_tenant() and o.id = req.state_id
		group by o.name`, args...)
	if err != nil {
		return err
	}
	var name string
	var n int
	var wait *float64
	if _, err := pgx.ForEachRow(rows, []any{&name, &n, &wait}, func() error {
		a := get(name)
		a.count = n
		if wait != nil {
			v := status.Round1(*wait)
			a.wait = &v
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

// phaseStays calcola le permanenze concluse: media, mediana, 90° percentile e rientri.
func phaseStays(ctx context.Context, tx pgx.Tx, reqCTE string, args []any, get func(string) *phaseAcc) error {
	// Permanenze concluse: ogni cambio di fase chiude la permanenza nella fase di partenza,
	// iniziata con il cambio precedente (o con la creazione).
	rows, err := tx.Query(ctx, reqCTE+`,
		mv as (
			select a.element_id, a.created_at as at, a.removed->>'name' as phase,
			       lag(a.created_at) over (partition by a.element_id order by a.created_at, a.id) as prev
			from activities a join req on req.id = a.element_id
			where a.kind = 'state'
		)
		select mv.phase, count(*), avg(extract(epoch from (mv.at - coalesce(mv.prev, req.created_at))) / 86400),
 percentile_cont(0.5) within group(order by extract(epoch from (mv.at-coalesce(mv.prev,req.created_at)))/86400),
 percentile_cont(0.9) within group(order by extract(epoch from (mv.at-coalesce(mv.prev,req.created_at)))/86400),
 count(*)-count(distinct mv.element_id)
		from mv join req on req.id = mv.element_id
		where mv.phase is not null
		group by mv.phase`, args...)
	if err != nil {
		return err
	}
	var name string
	var n int
	var avg, md, slow *float64
	var reentries int
	if _, err := pgx.ForEachRow(rows, []any{&name, &n, &avg, &md, &slow, &reentries}, func() error {
		a := get(name)
		a.stays = n
		a.reentries = reentries
		if md != nil && slow != nil {
			mid, high := status.Round1(*md), status.Round1(*slow)
			a.median = &mid
			a.p90 = &high
		}
		if avg != nil {
			v := status.Round1(*avg)
			a.avg = &v
		}
		return nil
	}); err != nil {
		return err
	}
	return nil
}

func (s *Service) finance(ctx context.Context, tx pgx.Tx, actor engine.Actor, d *Dashboard, reqCTE string, args []any, q func(string) string) error {
	st, err := finance.GetSettings(ctx, tx)
	if err != nil {
		return err
	}
	fs := FinanceStat{Currency: st.BaseCurrency, BudgetQuery: q("budget_approvato: presente"), CostQuery: q("con_costi: presente"), CanSeeDetails: finance.CanRead(actor)}
	// Per ogni richiesta: budget approvato (versioni correnti con i trasferimenti approvati),
	// consuntivo e impegnato degli aggregati della richiesta, dei suoi impatti e dei figli.
	if err := tx.QueryRow(ctx, reqCTE+financePerRequest+`
		select coalesce(sum(approved), 0)::bigint, coalesce(sum(actual), 0)::bigint, coalesce(sum(committed), 0)::bigint,
		       count(*) filter (where approved is not null),
		       count(*) filter (where id in (select rid from fam join cost_rollups r on r.element_id = fam.eid))
		from per`, args...).Scan(&fs.ApprovedCents, &fs.ActualCents, &fs.CommittedCents, &fs.WithBudget, &fs.WithCosts); err != nil {
		return err
	}
	if fs.ApprovedCents > 0 {
		v := status.Round1(float64(fs.ActualCents) * 100 / float64(fs.ApprovedCents))
		fs.ConsumptionPct = &v
	}
	if fs.CanSeeDetails {
		if err := financeDetails(ctx, tx, reqCTE, args, &fs); err != nil {
			return err
		}
	}
	d.Finance = fs
	return nil
}

// financePerRequest: per ogni richiesta, budget approvato (versioni correnti con i trasferimenti approvati),
// consuntivo e impegnato degli aggregati della richiesta, dei suoi impatti e dei figli.
const financePerRequest = `,
	fam as (
		select id as rid, id as eid from req
		union select x.request_id, x.element_id from ext_impact x join req on req.id = x.request_id
		union select e.parent_id, e.id from elements e join req on req.id = e.parent_id where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
	),
	cost as (
		select fam.rid, coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint as actual,
		       coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint as committed
		from cost_rollups r join fam on fam.eid = r.element_id group by fam.rid
	),
	bl as (
		select b.element_id as rid, l.id as line_id, l.amount_cents
		from budgets b join req on req.id = b.element_id
		join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
		where b.status = 'approved' and b.kind <> 'forecast'
	),
	bud as (
		select bl.rid, sum(bl.amount_cents
			+ coalesce((select sum(t.amount_cents) from budget_transfers t where t.to_line_id = bl.line_id and t.status = 'approved'), 0)
			- coalesce((select sum(t.amount_cents) from budget_transfers t where t.from_line_id = bl.line_id and t.status = 'approved'), 0))::bigint as approved
		from bl group by bl.rid
	),
	per as (
		select req.id, req.ref as key, req.title,
		       bud.approved, coalesce(cost.actual, 0) as actual, coalesce(cost.committed, 0) as committed
		from req left join bud on bud.rid = req.id left join cost on cost.rid = req.id
	)`

// financeDetails aggiunge al cruscotto le prime quindici richieste per costo e il riparto per categoria,
// visibili solo a chi può leggere la finanza.
func financeDetails(ctx context.Context, tx pgx.Tx, reqCTE string, args []any, fs *FinanceStat) error {
	rows, err := tx.Query(ctx, reqCTE+financePerRequest+`
		select key, title, coalesce(approved, 0), actual, committed from per
		where approved is not null or actual <> 0 or committed <> 0
		order by actual desc, coalesce(approved, 0) desc, key limit 15`, args...)
	if err != nil {
		return err
	}
	fs.ByRequest, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (RequestFinance, error) {
		var x RequestFinance
		err := r.Scan(&x.Key, &x.Title, &x.ApprovedCents, &x.ActualCents, &x.CommittedCents)
		if x.ApprovedCents > 0 {
			v := status.Round1(float64(x.ActualCents) * 100 / float64(x.ApprovedCents))
			x.ConsumptionPct = &v
		}
		return x, err
	})
	if err != nil {
		return err
	}
	rows, err = tx.Query(ctx, reqCTE+`,
		fam as (
			select id as rid, id as eid from req
			union select x.request_id, x.element_id from ext_impact x join req on req.id = x.request_id
			union select e.parent_id, e.id from elements e join req on req.id = e.parent_id where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id))
		)
		select c.name, c.nature, coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint,
		       coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint
		from cost_rollups r join (select distinct eid from fam) f on f.eid = r.element_id
		join cost_categories c on c.tenant_id = r.tenant_id and c.id = r.cost_category_id
		group by c.name, c.nature order by 3 desc, 1`, args...)
	if err != nil {
		return err
	}
	fs.ByCategory, err = pgx.CollectRows(rows, pgx.RowToStructByPos[CategoryCost])
	if err != nil {
		return err
	}
	if fs.ByRequest == nil {
		fs.ByRequest = []RequestFinance{}
	}
	if fs.ByCategory == nil {
		fs.ByCategory = []CategoryCost{}
	}
	return nil
}
