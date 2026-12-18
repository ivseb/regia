package portfolio

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Plafond è il plafond dell'esercizio in corso (o di quello collegato alla graduatoria).
type Plafond struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	EnvelopeCents  int64  `json:"envelope_cents"`
	AllocatedCents int64  `json:"allocated_cents"`
	ResidualCents  int64  `json:"residual_cents"`
	Linked         bool   `json:"linked"` // l'esercizio alimenta già la graduatoria
	Basis          string `json:"basis"`  // envelope | residual
}

// PlafondOf legge il plafond dell'esercizio collegato alla graduatoria o, in mancanza, di quello in corso; nil se nessun
// esercizio ha un plafond.
func PlafondOf(ctx context.Context, tx pgx.Tx) (*Plafond, error) {
	var pl Plafond
	var env *int64
	err := tx.QueryRow(ctx, `
		select f.id::text, f.name, f.envelope_cents,
		       coalesce((select sum(l.amount_cents) from budgets b join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
		                 where b.fiscal_year_id = f.id and b.status = 'approved' and b.kind <> 'forecast'), 0),
		       coalesce(f.id = fs.portfolio_fiscal_year_id, false), coalesce(fs.portfolio_basis, 'residual')
		from fiscal_years f left join finance_settings fs on fs.tenant_id = f.tenant_id
		where f.envelope_cents is not null and f.status <> 'closed'
		  and (f.id = fs.portfolio_fiscal_year_id or (f.start_date <= current_date and f.end_date >= current_date))
		order by coalesce(f.id = fs.portfolio_fiscal_year_id, false) desc, f.start_date desc limit 1`).
		Scan(&pl.ID, &pl.Name, &env, &pl.AllocatedCents, &pl.Linked, &pl.Basis)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if env == nil {
		return nil, nil
	}
	pl.EnvelopeCents = *env
	pl.ResidualCents = *env - pl.AllocatedCents // anche negativo: è lo stesso numero di «Finanza»
	return &pl, nil
}

type MeetingReview struct {
	Type     string  `json:"type"`
	Stage    string  `json:"stage"`
	Outcome  *string `json:"outcome"`
	Polarity *string `json:"polarity"`
}

type MeetingRequirements struct {
	Total    int `json:"total"`
	Verified int `json:"verified"`
}

// RequestUnitSponsor sono l'unità richiedente e gli sponsor (persone, gruppi o unità) di una richiesta.
type RequestUnitSponsor struct{ ID, Unit, Sponsor string }

// RequestUnitSponsors legge unità richiedente e sponsor delle richieste indicate.
func RequestUnitSponsors(ctx context.Context, tx pgx.Tx, ids []string) ([]RequestUnitSponsor, error) {
	rows, err := tx.Query(ctx, `
		select d.element_id::text, coalesce(u.name, ''),
		       coalesce((select string_agg(coalesce(m.display_name, g.name, ou.name), ', ' order by coalesce(m.display_name, g.name, ou.name))
		                 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = 'sponsor'
		                 left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		                 left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		                 left join org_units ou on ou.tenant_id = sh.tenant_id and ou.id = sh.org_unit_id
		                 where sh.element_id = d.element_id), '')
		from ext_demand d left join org_units u on u.tenant_id = d.tenant_id and u.id = d.requesting_unit_id
		where d.element_id = any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (RequestUnitSponsor, error) {
		var e RequestUnitSponsor
		return e, r.Scan(&e.ID, &e.Unit, &e.Sponsor)
	})
}

// RequestDependencies dà, per ogni richiesta indicata, le richieste da cui dipende (relazione «depends_on», anche
// attraverso gli impatti), senza elementi riservati che chi legge non vede e senza auto-dipendenze.
func RequestDependencies(ctx context.Context, tx pgx.Tx, ids []string) (map[string][]string, error) {
	out := map[string][]string{}
	deps, err := tx.Query(ctx, `select distinct coalesce(x.request_id,r.source_id)::text,coalesce(y.request_id,r.target_id)::text
 from relations r join relation_types rt on rt.id=r.type_id and rt.tenant_id=r.tenant_id and rt.key='depends_on'
 left join delivery_impacts x on x.tenant_id=r.tenant_id and x.element_id=r.source_id
 left join delivery_impacts y on y.tenant_id=r.tenant_id and y.element_id=r.target_id
 join elements a on a.tenant_id=r.tenant_id and a.id=r.source_id and a.deleted_at is null and (a.confidential_root_id is null or conf_viewer_ok(a.confidential_root_id))
 join elements b on b.tenant_id=r.tenant_id and b.id=r.target_id and b.deleted_at is null and (b.confidential_root_id is null or conf_viewer_ok(b.confidential_root_id))
 where coalesce(x.request_id,r.source_id)=any($1::uuid[]) and coalesce(y.request_id,r.target_id)=any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	var src, dst string
	if _, err = pgx.ForEachRow(deps, []any{&src, &dst}, func() error {
		if src != dst {
			out[src] = append(out[src], dst)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// PlannedReleaseDates dà, per ogni richiesta indicata, la prima data di rilascio pianificata.
func PlannedReleaseDates(ctx context.Context, tx pgx.Tx, ids []string) (map[string]string, error) {
	out := map[string]string{}
	dates, err := tx.Query(ctx, `select c.request_element_id::text,min(p.planned_for)::text from changes c join release_plans p on p.change_id=c.id and p.tenant_id=c.tenant_id where c.request_element_id=any($1::uuid[]) and p.status='planned' and p.planned_for is not null group by 1`, ids)
	if err != nil {
		return nil, err
	}
	var src, dst string
	if _, err = pgx.ForEachRow(dates, []any{&src, &dst}, func() error { out[src] = dst; return nil }); err != nil {
		return nil, err
	}
	return out, nil
}

// FirstProductionDays dà, per ogni richiesta indicata, il primo giorno in produzione.
func FirstProductionDays(ctx context.Context, tx pgx.Tx, ids []string) (map[string]string, error) {
	out := map[string]string{}
	actual, err := tx.Query(ctx, `select request_id::text,first_day::text from first_production where request_id=any($1::uuid[])`, ids)
	if err != nil {
		return nil, err
	}
	var src, dst string
	if _, err = pgx.ForEachRow(actual, []any{&src, &dst}, func() error { out[src] = dst; return nil }); err != nil {
		return nil, err
	}
	return out, nil
}

// MeetingReviewsOf dà le valutazioni non annullate né superate delle richieste indicate, per richiesta.
func MeetingReviewsOf(ctx context.Context, tx pgx.Tx, ids []string) (map[string][]MeetingReview, error) {
	rev := map[string][]MeetingReview{}
	rows, err := tx.Query(ctx, `select r.request_id::text, rt.name, r.stage, r.outcome_label, r.outcome_polarity
		from ext_review r join review_types rt on rt.tenant_id = r.tenant_id and rt.id = r.review_type_id
		where r.request_id = any($1::uuid[]) and r.stage <> 'cancelled' and r.superseded_by is null order by rt.name`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var rv MeetingReview
		if err := rows.Scan(&id, &rv.Type, &rv.Stage, &rv.Outcome, &rv.Polarity); err != nil {
			rows.Close()
			return nil, err
		}
		rev[id] = append(rev[id], rv)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return rev, nil
}

// MeetingRequirementsOf conta, per richiesta, i requisiti applicabili e quelli verificati.
func MeetingRequirementsOf(ctx context.Context, tx pgx.Tx, ids []string) (map[string]MeetingRequirements, error) {
	req := map[string]MeetingRequirements{}
	rows, err := tx.Query(ctx, `select request_id::text, count(*)::int, (count(*) filter (where stage = 'verified'))::int
		from ext_requirement where request_id = any($1::uuid[]) and stage not in ('waived', 'not_applicable') group by request_id`, ids)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id string
		var rq MeetingRequirements
		if err := rows.Scan(&id, &rq.Total, &rq.Verified); err != nil {
			rows.Close()
			return nil, err
		}
		req[id] = rq
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return req, nil
}

// PageRefByTitle dà il riferimento della pagina con quel titolo nello spazio, se c'è; pgx.ErrNoRows altrimenti.
func PageRefByTitle(ctx context.Context, tx pgx.Tx, spaceKey, title, pageType string) (string, error) {
	var ref string
	err := tx.QueryRow(ctx, `select e.ref from elements e
		join spaces sp on sp.tenant_id = e.tenant_id and sp.id = e.space_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id and t.key = $3
		where e.deleted_at is null and (e.confidential_root_id is null or conf_viewer_ok(e.confidential_root_id)) and sp.key = $1 and e.title = $2 limit 1`, spaceKey, title, pageType).Scan(&ref)
	return ref, err
}

// UnitName è il nome dell'unità organizzativa con quell'identificativo; pgx.ErrNoRows se non esiste.
func UnitName(ctx context.Context, tx pgx.Tx, id string) (string, error) {
	var name string
	err := tx.QueryRow(ctx, `select name from org_units where id::text = $1`, id).Scan(&name)
	return name, err
}

// AllocationOf dà l'identificativo dello stanziamento non archiviato dell'unità nel periodo; pgx.ErrNoRows se non c'è.
func AllocationOf(ctx context.Context, tx pgx.Tx, periodID, unitID string) (string, error) {
	var id string
	err := tx.QueryRow(ctx, `select id::text from budget_allocations where period_id::text = $1 and org_unit_id::text = $2 and not archived limit 1`,
		periodID, unitID).Scan(&id)
	return id, err
}
