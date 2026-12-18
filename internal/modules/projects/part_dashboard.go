package projects

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/platform/sqlval"
)

// Il cruscotto della parte: ciò che serve a chi la segue per gestirla, oltre a piano e conti di part.go.
// I conti nel tempo (consumato e impegnato per mese), le persone che ci hanno lavorato (ore registrate) e i
// rischi collegati alla parte. E «le mie parti»: le parti che l'attore segue, su tutti i progetti aperti.

// PartMonth: consumato e impegnato della parte in un mese (primo giorno del mese).
type PartMonth struct {
	Period         string `json:"period"`
	ActualCents    int64  `json:"actual_cents"`
	CommittedCents int64  `json:"committed_cents"`
}

// PartPerson: le ore registrate da una persona sul lavoro della parte.
type PartPerson struct {
	Name    string `json:"name"`
	Minutes int64  `json:"minutes"`
}

// PartBoard è il cruscotto della parte.
type PartBoard struct {
	Months []PartMonth  `json:"months"`
	People []PartPerson `json:"people"`
	Risks  []ItemRef    `json:"risks"`
	// CanSeeMoney: chi guarda vede importi e ore (segue la parte, pianifica il progetto o legge la finanza).
	CanSeeMoney bool `json:"can_see_money"`
	// CanLinkRisk: chi guarda collega e toglie i rischi della parte.
	CanLinkRisk bool `json:"can_link_risk"`
}

// partFamily: la parte, ciò che le sta sotto e la famiglia dell'area toccata da cui è nata.
const partFamily = `(select f.id from finance_family($1::uuid) f
	union select f.id from ext_work_package w, finance_family(w.impact_id) f where w.element_id = $1::uuid and w.impact_id is not null)`

// GetPartBoard restituisce il cruscotto del work package indicato.
func (s *Service) GetPartBoard(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string) (*PartBoard, error) {
	el, projectID, err := s.item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeWorkPackage {
		return nil, engine.ErrNotFound
	}
	out := &PartBoard{Months: []PartMonth{}, People: []PartPerson{}, Risks: []ItemRef{}}
	plans, err := canPlanPart(ctx, tx, actor, projectID, el.ID)
	if err != nil {
		return nil, err
	}
	out.CanSeeMoney = plans || finance.CanRead(actor)
	out.CanLinkRisk = plans || actor.Has("risk.admin")
	if out.CanSeeMoney {
		rows, err := tx.Query(ctx, `select to_char(r.period, 'YYYY-MM-DD'),
			  coalesce(sum(r.amount_base_cents) filter (where r.kind = 'actual'), 0)::bigint,
			  coalesce(sum(r.amount_base_cents) filter (where r.kind = 'committed'), 0)::bigint
			from cost_rollups r where r.element_id in `+partFamily+` group by r.period order by r.period`, el.ID)
		if err != nil {
			return nil, err
		}
		if out.Months, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (PartMonth, error) {
			var m PartMonth
			err := r.Scan(&m.Period, &m.ActualCents, &m.CommittedCents)
			return m, err
		}); err != nil {
			return nil, err
		}
		rows, err = tx.Query(ctx, `select m.display_name, sum(l.minutes)::bigint
			from work_logs l join members m on m.tenant_id = l.tenant_id and m.id = l.member_id
			where l.element_id in `+partFamily+` group by m.display_name order by 2 desc, 1`, el.ID)
		if err != nil {
			return nil, err
		}
		if out.People, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (PartPerson, error) {
			var p PartPerson
			err := r.Scan(&p.Name, &p.Minutes)
			return p, err
		}); err != nil {
			return nil, err
		}
	}
	if out.Risks, err = s.linkedRisks(ctx, tx, actor, []string{el.ID}); err != nil {
		return nil, err
	}
	return out, nil
}

// linkedRisks: i rischi aperti collegati agli elementi indicati (il primo è quello «di casa»: OwnLink vale lì).
func (s *Service) linkedRisks(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string) ([]ItemRef, error) {
	rows, err := tx.Query(ctx, `select distinct on (k.id) k.id::text, k.ref, k.title, coalesce(o.name, ''), v.ref,
		  (v.id = ($1::uuid[])[1] and coalesce(rel.created_by = $2::uuid, false))
		from relations rel
		join elements k on k.tenant_id = rel.tenant_id and k.deleted_at is null and (k.confidential_root_id is null or conf_viewer_ok(k.confidential_root_id))
		  and k.id = case when rel.source_id = any($1::uuid[]) then rel.target_id else rel.source_id end
		join elements v on v.tenant_id = rel.tenant_id and v.id = case when rel.source_id = any($1::uuid[]) then rel.source_id else rel.target_id end
		join element_types t on t.tenant_id = k.tenant_id and t.id = k.type_id and t.key = 'risk'
		left join options o on o.tenant_id = k.tenant_id and o.id = k.state_id
		where (rel.source_id = any($1::uuid[]) or rel.target_id = any($1::uuid[]))
		  and coalesce(o.category, '') not in ('done', 'cancelled')
		order by k.id, (v.id = ($1::uuid[])[1]) desc limit 20`, ids, sqlval.Nullable(actor.MemberID))
	if err != nil {
		return nil, err
	}
	risks, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ItemRef, error) {
		ir := ItemRef{Kind: "risk"}
		err := r.Scan(&ir.ID, &ir.Key, &ir.Title, &ir.State, &ir.Via, &ir.OwnLink)
		return ir, err
	})
	if err != nil {
		return nil, err
	}
	// I rischi si vedono in breve (chiave, titolo, stato) anche senza leggere il registro.
	if risks, err = limitRefs(ctx, tx, s.reader(actor.Brief()), risks); err != nil {
		return nil, err
	}
	full := s.reader(actor)
	for i := range risks {
		ok, err := full.can(ctx, tx, risks[i].ID)
		if err != nil {
			return nil, err
		}
		risks[i].NoAccess = !ok
	}
	if risks == nil {
		risks = []ItemRef{}
	}
	return risks, nil
}

// MyPart: una parte che l'attore segue, con ciò che gli serve per decidere dove guardare.
type MyPart struct {
	Part
	Project      Ref     `json:"project"`
	ProjectState string  `json:"project_state"`
	Progress     float64 `json:"progress"`
	Start        *string `json:"start"`
	End          *string `json:"end"`
	VarianceDays *int    `json:"variance_days"`
	// NextMilestone: la prossima milestone della parte non ancora raggiunta.
	NextMilestone *ItemRef `json:"next_milestone"`
	// OpenRisks: i rischi aperti collegati alla parte.
	OpenRisks int `json:"open_risks"`
}

// MyParts: le parti che l'attore segue.
type MyParts struct {
	Currency string   `json:"currency"`
	Parts    []MyPart `json:"parts"`
}

// GetMyParts elenca le parti dei progetti aperti in cui l'attore ha un ruolo che pianifica la parte.
func (s *Service) GetMyParts(ctx context.Context, tx pgx.Tx, actor engine.Actor) (*MyParts, error) {
	st, err := finance.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &MyParts{Currency: st.BaseCurrency, Parts: []MyPart{}}
	if ok, err := installed(ctx, tx); err != nil || !ok || actor.MemberID == "" {
		return out, err
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlansPart)
	if err != nil || len(roles) == 0 {
		return out, err
	}
	rows, err := tx.Query(ctx, `select w.element_id::text, w.project_id::text, coalesce(po.name, '')
		from ext_work_package w
		join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		join elements p on p.tenant_id = w.tenant_id and p.id = w.project_id and p.deleted_at is null
		left join options po on po.tenant_id = p.tenant_id and po.id = p.state_id
		where coalesce(o.category, '') not in ('done', 'cancelled') and coalesce(po.category, '') not in ('done', 'cancelled')
		  and exists (select 1 from stakeholders sh join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		    where sh.element_id = w.element_id and r.key = any($2)
		      and (sh.member_id = $1::uuid or sh.group_id in (select member_groups($1::uuid))))
		order by p.number, e.number limit 200`, actor.MemberID, roles)
	if err != nil {
		return nil, err
	}
	type hit struct{ wp, project, state string }
	hits, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (hit, error) {
		var h hit
		err := r.Scan(&h.wp, &h.project, &h.state)
		return h, err
	})
	if err != nil {
		return nil, err
	}
	plans := map[string]*Plan{}
	for _, h := range hits {
		proj, err := s.eng.Get(ctx, tx, actor, h.project)
		if errors.Is(err, engine.ErrNotFound) || errors.Is(err, engine.ErrForbidden) {
			continue
		}
		if err != nil {
			return nil, err
		}
		ps, err := s.parts(ctx, tx, actor, proj, h.wp)
		if err != nil {
			return nil, err
		}
		if len(ps.Parts) != 1 {
			continue
		}
		mp := MyPart{Part: ps.Parts[0], Project: ps.Project, ProjectState: h.state}
		plan, ok := plans[h.project]
		if !ok {
			if _, plan, err = s.Numbers(ctx, tx, actor, proj.Key); err != nil {
				if !errors.Is(err, engine.ErrNotFound) && !errors.Is(err, engine.ErrForbidden) {
					return nil, err
				}
				plan = nil
			}
			plans[h.project] = plan
		}
		if plan != nil {
			for i := range plan.Items {
				it := &plan.Items[i]
				switch {
				case it.ID == h.wp:
					mp.Progress, mp.Start, mp.End, mp.VarianceDays = it.Progress, it.Start, it.End, it.VarianceDays
				case it.Kind == TypeMilestone && it.ParentID != nil && *it.ParentID == h.wp && it.StateCategory != "done" && it.StateCategory != "cancelled":
					if d := it.End; d != nil && (mp.NextMilestone == nil || mp.NextMilestone.Date == nil || *d < *mp.NextMilestone.Date) {
						r := ItemRef{ID: it.ID, Key: it.Key, Title: it.Title, Kind: it.Kind, Date: d, State: it.State}
						mp.NextMilestone = &r
					}
				}
			}
		}
		risks, err := s.linkedRisks(ctx, tx, actor, []string{h.wp})
		if err != nil {
			return nil, err
		}
		mp.OpenRisks = len(risks)
		out.Parts = append(out.Parts, mp)
	}
	return out, nil
}

// followsAPart: l'attore segue almeno una parte aperta del progetto (un ruolo che pianifica la parte).
func followsAPart(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string) (bool, error) {
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlansPart)
	if err != nil || len(roles) == 0 {
		return false, err
	}
	var ok bool
	err = tx.QueryRow(ctx, `select exists (select 1 from ext_work_package w
		join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
		join stakeholders sh on sh.tenant_id = w.tenant_id and sh.element_id = w.element_id
		join stakeholder_roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id and r.key = any($3)
		where w.project_id = $1::uuid and (sh.member_id = $2::uuid or sh.group_id in (select member_groups($2::uuid))))`,
		projectID, actor.MemberID, roles).Scan(&ok)
	return ok, err
}
