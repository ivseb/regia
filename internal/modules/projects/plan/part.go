package plan

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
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
const FactPartsToAccept = "parts_to_accept"

// CanPlanPart dice chi pianifica dentro un work package.
func CanPlanPart(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, wpID string) (bool, error) {
	if ok, err := core.CanPlan(ctx, tx, actor, projectID); err != nil || ok {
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
	case el.TypeKey == core.TypeWorkPackage:
		return el.ID
	case el.ParentID != nil:
		return *el.ParentID
	}
	return ""
}

// canPlanItem dice chi modifica una voce del piano. Dentro la parte chi la segue fa tutto; sul work package stesso
// non tocca ciò che decide chi coordina (titolo, fase, modo di consegna, team, applicazione, fornitore, peso).
func canPlanItem(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, el *engine.Element) (bool, error) {
	if el.TypeKey == core.TypeWorkPackage {
		return core.CanPlan(ctx, tx, actor, projectID)
	}
	return CanPlanPart(ctx, tx, actor, projectID, partOf(el))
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
	Project  core.Ref `json:"project"`
	Currency string   `json:"currency"`
	Parts    []Part   `json:"parts"`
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
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	return s.Parts(ctx, tx, actor, proj, "")
}

// GetPart restituisce il quadro limitato al work package indicato.
func (s *Service) GetPart(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string) (*Parts, error) {
	el, projectID, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != core.TypeWorkPackage {
		return nil, engine.ErrNotFound
	}
	proj, err := s.Eng.Get(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	return s.Parts(ctx, tx, actor, proj, el.ID)
}

// shapePartsForActor completa ogni parte con i ruoli e i permessi di chi guarda, conta quelle da accettare e somma gli
// importi, togliendoli dalle parti che chi guarda non può vedere.
func shapePartsForActor(ctx context.Context, tx pgx.Tx, actor engine.Actor, out *Parts, roles []string) error {
	var err error
	for i := range out.Parts {
		p := &out.Parts[i]
		if p.Roles, err = partRoles(ctx, tx, p.ID, roles); err != nil {
			return err
		}
		if p.CanPlan = out.CanAssign; !p.CanPlan {
			if p.CanPlan, err = engine.HasRole(ctx, tx, p.ID, actor.MemberID, roles); err != nil {
				return err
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
	return nil
}

// Parts costruisce la vista delle parti del progetto (work package con i loro numeri); con only si limita a una parte.
func (s *Service) Parts(ctx context.Context, tx pgx.Tx, actor engine.Actor, proj *engine.Element, only string) (*Parts, error) {
	st, err := finance.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	out := &Parts{Project: core.Ref{ID: proj.ID, Key: proj.Key, Title: proj.Title}, Currency: st.BaseCurrency, Parts: []Part{}}
	if out.CanAssign, err = core.CanPlan(ctx, tx, actor, proj.ID); err != nil {
		return nil, err
	}
	if m, cat, err := s.Eng.MeaningOfElement(ctx, tx, proj.ID); err != nil {
		return nil, err
	} else if m == engine.MeaningExecution || m == engine.MeaningClosure || cat == "done" {
		out.Started = true
	}
	rows, err := suppliersql.New(tx).Parts(ctx, suppliersql.PartsParams{ProjectID: proj.ID, OnlyID: &only, Milestone: core.TypeMilestone})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out.Parts = append(out.Parts, Part{ID: r.EID, Key: r.Ref, Title: r.Title, State: r.State, StateCategory: r.Category, Team: r.Team,
			EstimateCostCents: r.EstimateCostCents, EstimateFromArea: r.EstimateFromArea, BudgetCents: r.BudgetCents, ActualCents: r.ActualCents,
			CommittedCents: r.CommittedCents, Milestones: int(r.Milestones), Priority: partPriority(r.Priority), Accepted: accepted(r.Category), Roles: []PartRole{}})
	}
	roles, err := engine.RolesWith(ctx, tx, engine.CapPlansPart)
	if err != nil {
		return nil, err
	}
	// Gli importi li vede chi pianifica il progetto, chi segue la parte e chi legge la finanza.
	out.CanSeeMoney = out.CanAssign || finance.CanRead(actor)
	if err := shapePartsForActor(ctx, tx, actor, out, roles); err != nil {
		return nil, err
	}
	if only != "" && len(out.Parts) == 1 && out.Parts[0].CanPlan {
		out.CanSeeMoney = true
	}
	if out.CanSeeMoney {
		if out.ApprovedCents, err = ApprovedOfProject(ctx, tx, proj.ID); err != nil {
			return nil, err
		}
		unlocked, err := UnlockedForEach(ctx, tx, map[string]*int64{proj.ID: out.ApprovedCents})
		if err != nil {
			return nil, err
		}
		out.UnlockedCents = unlocked[proj.ID]
	}
	return out, nil
}

// businessPriority: la priorità per il business di una voce di piano. Ce l'ha il work package nato da un'area
// toccata che ha un posto nell'ordine della richiesta; per tutto il resto è vuota.
func businessPriority(ctx context.Context, tx pgx.Tx, itemID string) (*int, error) {
	priority, err := suppliersql.New(tx).BusinessPriority(ctx, itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return partPriority(priority), err
}

func partPriority(priority *int32) *int {
	if priority == nil {
		return nil
	}
	value := int(*priority)
	return &value
}

// partRoles: i ruoli che seguono la parte e chi li ha, nell'ordine dei ruoli dell'organizzazione.
func partRoles(ctx context.Context, tx pgx.Tx, wpID string, roles []string) ([]PartRole, error) {
	out := []PartRole{}
	if len(roles) == 0 {
		return out, nil
	}
	rows, err := suppliersql.New(tx).PartRoles(ctx, suppliersql.PartRolesParams{ElementID: &wpID, Key: roles})
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		out = append(out, PartRole{Key: r.Key, Name: r.Name, Holders: r.Holders})
	}
	return out, nil
}

// ApprovedOfProject: il budget approvato del progetto e delle richieste da cui nasce (versioni correnti).
func ApprovedOfProject(ctx context.Context, tx pgx.Tx, projectID string) (*int64, error) {
	return suppliersql.New(tx).Approved(ctx, projectID)
}

// PartMoney: gli importi della parte. Un campo assente resta com'è; Clear lo svuota per nome.
type PartMoney struct {
	EstimateCostCents *int64   `json:"estimate_cost_cents"`
	BudgetCents       *int64   `json:"budget_cents"`
	Clear             []string `json:"clear,omitempty"`
}

// partClearFlags legge i campi da svuotare (stima di costo, quota di budget) e rifiuta ogni altro nome.
func partClearFlags(clear []string) (clearEstimate, clearBudget bool, err error) {
	for _, name := range clear {
		switch name {
		case "estimate_cost_cents":
			clearEstimate = true
		case "budget_cents":
			clearBudget = true
		default:
			return false, false, engine.InvalidValue("clear", "si svuotano solo la stima di costo e la quota di budget")
		}
	}
	return clearEstimate, clearBudget, nil
}

// checkPartBudgetShare controlla che la quota della parte, sommata alle altre, non superi il budget approvato né la parte sbloccata a tranche.
func checkPartBudgetShare(ctx context.Context, tx pgx.Tx, projectID, elementID string, budget int64) error {
	approved, err := ApprovedOfProject(ctx, tx, projectID)
	if err != nil {
		return err
	}
	others, err := suppliersql.New(tx).Others(ctx, suppliersql.OthersParams{ProjectID: projectID, ElementID: elementID})
	if err != nil {
		return err
	}
	if approved != nil && others+budget > *approved {
		return engine.InvalidCode("validation.projects.part_over_budget", "budget_cents",
			"le quote assegnate alle parti superano il budget approvato del progetto")
	}
	if err := checkPartInUnlocked(ctx, tx, projectID, elementID, approved, others, budget); err != nil {
		return err
	}
	return nil
}

// checkPartMoneyRights controlla che chi scrive possa pianificare il progetto (per la quota di budget) e la parte (per la stima).
func checkPartMoneyRights(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID, partID string, touchEstimate, touchBudget bool) error {
	if touchBudget {
		if ok, err := core.CanPlan(ctx, tx, actor, projectID); err != nil || !ok {
			return core.FirstErr(err, engine.ErrForbidden)
		}
	}
	if touchEstimate {
		if ok, err := CanPlanPart(ctx, tx, actor, projectID, partID); err != nil || !ok {
			return core.FirstErr(err, engine.ErrForbidden)
		}
	}
	return nil
}

// SetPartMoney scrive la stima di costo (chi pianifica la parte) e la quota di budget (chi pianifica il progetto).
// La somma delle quote non supera il budget approvato, quando un budget approvato c'è; con il budget a tranche
// (tranche.go) non supera nemmeno ciò che è sbloccato.
func (s *Service) SetPartMoney(ctx context.Context, tx pgx.Tx, actor engine.Actor, itemRef string, in PartMoney) (*Parts, error) {
	el, projectID, err := s.Item(ctx, tx, actor, itemRef)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != core.TypeWorkPackage {
		return nil, engine.ErrNotFound
	}
	clearEstimate, clearBudget, err := partClearFlags(in.Clear)
	if err != nil {
		return nil, err
	}
	touchEstimate, touchBudget := in.EstimateCostCents != nil || clearEstimate, in.BudgetCents != nil || clearBudget
	if !touchEstimate && !touchBudget {
		return nil, engine.Required("estimate_cost_cents", "indica la stima di costo o la quota di budget")
	}
	if (in.EstimateCostCents != nil && *in.EstimateCostCents < 0) || (in.BudgetCents != nil && *in.BudgetCents < 0) {
		return nil, engine.InvalidCode("validation.projects.part_amount", "budget_cents", "l'importo non può essere negativo")
	}
	if err := checkPartMoneyRights(ctx, tx, actor, projectID, el.ID, touchEstimate, touchBudget); err != nil {
		return nil, err
	}
	if in.BudgetCents != nil {
		if err := checkPartBudgetShare(ctx, tx, projectID, el.ID, *in.BudgetCents); err != nil {
			return nil, err
		}
	}
	if err := suppliersql.New(tx).SetPartMoney(ctx, suppliersql.SetPartMoneyParams{ElementID: el.ID, ClearEstimate: &clearEstimate, Estimate: in.EstimateCostCents, ClearBudget: &clearBudget, Budget: in.BudgetCents}); err != nil {
		return nil, err
	}
	what := []string{}
	if touchEstimate {
		what = append(what, "estimate_cost")
	}
	if touchBudget {
		what = append(what, "budget")
	}
	if err := engine.AddActivity(ctx, tx, el.ID, actor.MemberID, "field", "part_money", struct {
		Changed           string `json:"changed"`
		EstimateCostCents *int64 `json:"estimate_cost_cents"`
		BudgetCents       *int64 `json:"budget_cents"`
	}{strings.Join(what, ","), in.EstimateCostCents, in.BudgetCents}, nil); err != nil {
		return nil, err
	}
	proj, err := s.Eng.Get(ctx, tx, actor, projectID)
	if err != nil {
		return nil, err
	}
	return s.Parts(ctx, tx, actor, proj, el.ID)
}

// PartsToAcceptFact: quante parti del progetto la loro area non ha ancora accettato. Serve al cancello che lascia
// partire il progetto solo quando ogni area ha preso in carico la sua parte.
func (s *Service) PartsToAcceptFact(ctx context.Context, tx pgx.Tx, el *engine.Element, f engine.Facts) error {
	n, err := suppliersql.New(tx).PartsToAccept(ctx, el.ID)
	if err != nil {
		return err
	}
	f.Set(FactPartsToAccept, float64(n))
	return nil
}
