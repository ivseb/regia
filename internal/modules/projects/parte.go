package projects

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
)

// La parte del progetto: il work package come strumento di chi lo segue.
//
// Chi coordina il progetto lo divide in parti, una per area toccata, e ne guarda l'insieme. Ogni area segue la sua
// parte: la accetta, nomina chi la segue, la stima, la pianifica (attività, milestone, dipendenze) e ne tiene i conti
// dentro la quota di budget che il progetto le assegna. Chi può cosa:
//   - pianificare dentro la parte: chi pianifica il progetto, oppure chi ha sul work package un ruolo con la
//     capacità «plans_part» (di partenza il referente del team e il PM d'area);
//   - la stima di costo della parte: chi pianifica la parte;
//   - la quota di budget: solo chi pianifica il progetto.
// Nessun nome di ruolo o di fase è scritto qui: contano la capacità del ruolo e la categoria della fase.

// FactPartsToAccept: quante parti del progetto non sono ancora state accettate dalla loro area.
const FactPartsToAccept = "parti_da_accettare"

// canPlanPart dice chi pianifica dentro un work package.
func canPlanPart(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, wpID string) (bool, error) {
	if ok, err := canPlan(ctx, tx, actor, projectID); err != nil || ok {
		return ok, err
	}
	if wpID == "" {
		return false, nil
	}
	return engine.HasRoleWith(ctx, tx, wpID, actor.MemberID, engine.CapPlansPart)
}

// partOf: il work package a cui appartiene la voce (lei stessa, o il work package dell'attività o della milestone).
func partOf(el *engine.Element) string {
	switch {
	case el.TypeKey == TypeWorkPackage:
		return el.ID
	case el.ParentID != nil:
		return *el.ParentID
	}
	return ""
}

// canPlanItem dice chi modifica una voce del piano. Dentro la parte chi la segue fa tutto; sul work package stesso
// non tocca ciò che decide chi coordina (titolo, fase, modo di consegna, team, applicazione, fornitore, peso).
func canPlanItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, el *engine.Element) (bool, error) {
	if el.TypeKey == TypeWorkPackage {
		return canPlan(ctx, tx, actor, projectID)
	}
	return canPlanPart(ctx, tx, actor, projectID, partOf(el))
}

// PartRole è un ruolo che segue la parte, con chi lo ha.
type PartRole struct {
	Key     string   `json:"key"`
	Name    string   `json:"name"`
	Holders []string `json:"holders"`
}

// Part è una parte del progetto vista da chi ne tiene i conti.
type Part struct {
	ID            string     `json:"id"`
	Key           string     `json:"key"`
	Title         string     `json:"title"`
	State         string     `json:"state"`
	StateCategory string     `json:"state_category"`
	Team          *string    `json:"team"`
	Accepted      bool       `json:"accepted"`
	Roles         []PartRole `json:"roles"`
	// Stima di costo: quella scritta sulla parte; se manca vale quella dell'area toccata da cui la parte nasce.
	EstimateCostCents *int64 `json:"estimate_cost_cents"`
	EstimateFromArea  bool   `json:"estimate_from_area"`
	BudgetCents       *int64 `json:"budget_cents"`
	ActualCents       int64  `json:"actual_cents"`
	CommittedCents    int64  `json:"committed_cents"`
	Milestones        int    `json:"milestones"`
	CanPlan           bool   `json:"can_plan"`
	// Priority: il posto, nell'ordine di priorità della richiesta, dell'area toccata da cui la parte nasce
	// (1 = la prima). Si legge dal legame con l'area, non si copia; vuoto = l'area non ha un ordine, o la parte
	// non nasce da un'area.
	Priority *int `json:"priority"`
}

// Parts è il quadro delle parti del progetto.
type Parts struct {
	Project  Ref    `json:"project"`
	Currency string `json:"currency"`
	Parts    []Part `json:"parts"`
	// Somme: quote assegnate, stime, consumato; e il budget approvato del progetto e delle sue richieste.
	BudgetCents   int64  `json:"budget_cents"`
	EstimateCents int64  `json:"estimate_cents"`
	ActualCents   int64  `json:"actual_cents"`
	ApprovedCents *int64 `json:"approved_cents"`
	// UnlockedCents: con il budget a tranche (tranche.go), quanto del budget approvato è sbloccato; le quote stanno lì dentro.
	UnlockedCents *int64 `json:"unlocked_cents,omitempty"`
	ToAccept      int    `json:"to_accept"`
	// Started: il progetto è già in esecuzione (o oltre): le parti da accettare non lo fermano più, vanno recuperate.
	Started bool `json:"started"`
	// CanAssign: chi guarda assegna le quote (pianifica il progetto). CanSeeMoney: vede gli importi.
	CanAssign   bool `json:"can_assign"`
	CanSeeMoney bool `json:"can_see_money"`
}

// accepted: la parte è accettata quando la sua fase è di lavoro o conclusa.
func accepted(category string) bool { return category == "in_progress" || category == "done" }

// GetParts restituisce le parti del progetto.
func (s *Service) GetParts(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef string) (*Parts, error) {
	proj, err := s.project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	return s.parts(ctx, tx, actor, proj, "")
}

// GetPart restituisce il quadro limitato al work package indicato.
func (s *Service) GetPart(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string) (*Parts, error) {
	el, projectID, err := s.item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeWorkPackage {
		return nil, engine.ErrNotFound
	}
	proj, err := s.eng.Get(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	return s.parts(ctx, tx, actor, proj, el.ID)
}

func (s *Service) parts(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, only string) (*Parts, error) {
	st, err := finance.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &Parts{Project: Ref{ID: proj.ID, Key: proj.Key, Title: proj.Title}, Currency: st.BaseCurrency, Parts: []Part{}}
	if out.CanAssign, err = canPlan(ctx, tx, actor, proj.ID); err != nil {
		return nil, err
	}
	if m, cat, err := s.eng.MeaningOfElement(ctx, tx, proj.ID); err != nil {
		return nil, err
	} else if m == engine.MeaningEsecuzione || m == engine.MeaningChiusura || cat == "done" {
		out.Started = true
	}
	rows, err := tx.Query(ctx, `
		select e.id::text, e.ref, e.title, coalesce(o.name, ''), coalesce(o.category, ''), t.name,
		       coalesce(w.estimate_cost_cents, x.estimate_cost_cents), w.estimate_cost_cents is null and x.estimate_cost_cents is not null,
		       w.budget_cents,
		       coalesce((select sum(r.amount_base_cents) filter (where r.kind = 'actual') from cost_rollups r
		                 where r.element_id in (select f.id from finance_family(e.id) f)
		                    or (w.impact_id is not null and r.element_id in (select f.id from finance_family(w.impact_id) f))), 0)::bigint,
		       coalesce((select sum(r.amount_base_cents) filter (where r.kind = 'committed') from cost_rollups r
		                 where r.element_id in (select f.id from finance_family(e.id) f)
		                    or (w.impact_id is not null and r.element_id in (select f.id from finance_family(w.impact_id) f))), 0)::bigint,
		       (select count(*) from elements m join element_types mt on mt.tenant_id = m.tenant_id and mt.id = m.type_id and mt.key = $3
		         where m.parent_id = e.id and m.deleted_at is null)::int,
		       impact_priority(coalesce(w.impact_id, w.restart_impact_id))
		from ext_work_package w
		join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		left join teams t on t.tenant_id = w.tenant_id and t.id = w.team_id
		left join ext_impact x on x.tenant_id = w.tenant_id and x.element_id = coalesce(w.impact_id, w.restart_impact_id)
		where w.project_id = $1 and coalesce(o.category, '') <> 'cancelled' and ($2 = '' or e.id::text = $2)
		order by e.number`, proj.ID, only, TypeMilestone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var p Part
		if err := rows.Scan(&p.ID, &p.Key, &p.Title, &p.State, &p.StateCategory, &p.Team, &p.EstimateCostCents, &p.EstimateFromArea,
			&p.BudgetCents, &p.ActualCents, &p.CommittedCents, &p.Milestones, &p.Priority); err != nil {
			return nil, err
		}
		p.Accepted, p.Roles = accepted(p.StateCategory), []PartRole{}
		out.Parts = append(out.Parts, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlansPart)
	if err != nil {
		return nil, err
	}
	// Gli importi li vede chi pianifica il progetto, chi segue la parte e chi legge la finanza.
	out.CanSeeMoney = out.CanAssign || finance.CanRead(actor)
	for i := range out.Parts {
		p := &out.Parts[i]
		if p.Roles, err = partRoles(ctx, tx, p.ID, roles); err != nil {
			return nil, err
		}
		if p.CanPlan = out.CanAssign; !p.CanPlan {
			if p.CanPlan, err = engine.HasRole(ctx, tx, p.ID, actor.MemberID, roles); err != nil {
				return nil, err
			}
		}
		if !p.Accepted {
			out.ToAccept++
		}
		if !out.CanSeeMoney && !p.CanPlan {
			p.EstimateCostCents, p.BudgetCents, p.ActualCents, p.CommittedCents = nil, nil, 0, 0
			continue
		}
		if p.BudgetCents != nil {
			out.BudgetCents += *p.BudgetCents
		}
		if p.EstimateCostCents != nil {
			out.EstimateCents += *p.EstimateCostCents
		}
		out.ActualCents += p.ActualCents
	}
	if only != "" && len(out.Parts) == 1 && out.Parts[0].CanPlan {
		out.CanSeeMoney = true
	}
	if out.CanSeeMoney {
		if out.ApprovedCents, err = approvedOfProject(ctx, tx, proj.ID); err != nil {
			return nil, err
		}
		if out.UnlockedCents, err = unlockedFor(ctx, tx, proj.ID, out.ApprovedCents); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// businessPriority: la priorità per il business di una voce di piano. Ce l'ha il work package nato da un'area
// toccata che ha un posto nell'ordine della richiesta; per tutto il resto è vuota.
func businessPriority(ctx context.Context, tx pgx.Tx, itemID string) (*int, error) {
	var p *int
	err := tx.QueryRow(ctx, "select impact_priority(coalesce(w.impact_id, w.restart_impact_id)) from ext_work_package w where w.element_id = $1", itemID).Scan(&p)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

// partRoles: i ruoli che seguono la parte e chi li ha, nell'ordine dei ruoli dell'organizzazione.
func partRoles(ctx context.Context, tx pgx.Tx, wpID string, roles []string) ([]PartRole, error) {
	out := []PartRole{}
	if len(roles) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `
		select r.key, r.name, coalesce(array_agg(coalesce(m.display_name, g.name) order by coalesce(m.display_name, g.name))
		         filter (where sh.element_id is not null), '{}')
		from stakeholder_roles r
		left join stakeholders sh on sh.tenant_id = r.tenant_id and sh.role_id = r.id and sh.element_id = $1
		left join members m on m.tenant_id = sh.tenant_id and m.id = sh.member_id
		left join groups g on g.tenant_id = sh.tenant_id and g.id = sh.group_id
		where r.key = any($2)
		group by r.key, r.name order by r.name`, wpID, roles)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var r PartRole
		if err := rows.Scan(&r.Key, &r.Name, &r.Holders); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// approvedOfProject: il budget approvato del progetto e delle richieste da cui nasce (versioni correnti).
func approvedOfProject(ctx context.Context, tx pgx.Tx, projectID string) (*int64, error) {
	var cents *int64
	err := tx.QueryRow(ctx, `
		select sum(l.amount_cents) from budgets b
		join budget_lines l on l.tenant_id = b.tenant_id and l.budget_id = b.id
		where b.status = 'approved' and b.kind <> 'forecast'
		  and (b.element_id = $1 or b.element_id in (select request_id from project_requests where project_id = $1))`, projectID).Scan(&cents)
	return cents, err
}

// PartMoney: gli importi della parte. Un campo assente resta com'è; Clear lo svuota per nome.
type PartMoney struct {
	EstimateCostCents *int64   `json:"estimate_cost_cents"`
	BudgetCents       *int64   `json:"budget_cents"`
	Clear             []string `json:"clear,omitempty"`
}

// SetPartMoney scrive la stima di costo (chi pianifica la parte) e la quota di budget (chi pianifica il progetto).
// La somma delle quote non supera il budget approvato, quando un budget approvato c'è; con il budget a tranche
// (tranche.go) non supera nemmeno ciò che è sbloccato.
func (s *Service) SetPartMoney(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string, in PartMoney) (*Parts, error) {
	el, projectID, err := s.item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != TypeWorkPackage {
		return nil, engine.ErrNotFound
	}
	clearEstimate, clearBudget := false, false
	for _, name := range in.Clear {
		switch name {
		case "estimate_cost_cents":
			clearEstimate = true
		case "budget_cents":
			clearBudget = true
		default:
			return nil, engine.InvalidValue("clear", "si svuotano solo la stima di costo e la quota di budget")
		}
	}
	touchEstimate, touchBudget := in.EstimateCostCents != nil || clearEstimate, in.BudgetCents != nil || clearBudget
	if !touchEstimate && !touchBudget {
		return nil, engine.Required("estimate_cost_cents", "indica la stima di costo o la quota di budget")
	}
	if (in.EstimateCostCents != nil && *in.EstimateCostCents < 0) || (in.BudgetCents != nil && *in.BudgetCents < 0) {
		return nil, engine.InvalidCode("validation.projects.part_amount", "budget_cents", "l'importo non può essere negativo")
	}
	if touchBudget {
		if ok, err := canPlan(ctx, tx, actor, projectID); err != nil || !ok {
			return nil, firstErr(err, engine.ErrForbidden)
		}
	}
	if touchEstimate {
		if ok, err := canPlanPart(ctx, tx, actor, projectID, el.ID); err != nil || !ok {
			return nil, firstErr(err, engine.ErrForbidden)
		}
	}
	if in.BudgetCents != nil {
		approved, err := approvedOfProject(ctx, tx, projectID)
		if err != nil {
			return nil, err
		}
		var others int64
		if err := tx.QueryRow(ctx, `select coalesce(sum(w.budget_cents), 0) from ext_work_package w
			join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
			left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
			where w.project_id = $1 and w.element_id <> $2 and coalesce(o.category, '') <> 'cancelled'`, projectID, el.ID).Scan(&others); err != nil {
			return nil, err
		}
		if approved != nil && others+*in.BudgetCents > *approved {
			return nil, engine.InvalidCode("validation.projects.part_over_budget", "budget_cents",
				"le quote assegnate alle parti superano il budget approvato del progetto")
		}
		if err := checkPartInUnlocked(ctx, tx, projectID, el.ID, approved, others, *in.BudgetCents); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `update ext_work_package set
		estimate_cost_cents = case when $2 then null else coalesce($3, estimate_cost_cents) end,
		budget_cents = case when $4 then null else coalesce($5, budget_cents) end
		where element_id = $1`, el.ID, clearEstimate, in.EstimateCostCents, clearBudget, in.BudgetCents); err != nil {
		return nil, err
	}
	what := []string{}
	if touchEstimate {
		what = append(what, "estimate_cost")
	}
	if touchBudget {
		what = append(what, "budget")
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "field", "part_money", map[string]any{"changed": strings.Join(what, ","),
		"estimate_cost_cents": in.EstimateCostCents, "budget_cents": in.BudgetCents}, nil); err != nil {
		return nil, err
	}
	proj, err := s.eng.Get(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	return s.parts(ctx, tx, actor, proj, el.ID)
}

// partsToAcceptFact: quante parti del progetto la loro area non ha ancora accettato. Serve al cancello che lascia
// partire il progetto solo quando ogni area ha preso in carico la sua parte.
func (s *Service) partsToAcceptFact(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from ext_work_package w
		join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id and e.deleted_at is null
		left join options o on o.tenant_id = e.tenant_id and o.id = e.state_id
		where w.project_id = $1 and coalesce(o.category, '') not in ('in_progress', 'done', 'cancelled')`, el.ID).Scan(&n); err != nil {
		return err
	}
	f.Set(FactPartsToAccept, float64(n))
	return nil
}
