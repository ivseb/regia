package program

import (
	"context"
	"errors"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/internal/suppliersql"
	"regia/internal/modules/projects/numbers"
	"regia/internal/modules/projects/plan"
	"regia/internal/platform/audit"
	"regia/internal/platform/sqlval"
)

// Milestone è una milestone nella roadmap del programma.
type RoadmapMilestone struct {
	ID            string  `json:"id"`
	Key           string  `json:"key"`
	Title         string  `json:"title"`
	Date          *string `json:"date"`
	BaselineDate  *string `json:"baseline_date"`
	StateCategory string  `json:"state_category"`
	Contractual   bool    `json:"contractual"`
	DaysLate      int     `json:"days_late"`
	Restricted    bool    `json:"restricted,omitempty"`
}

// ProgramProject è un progetto del programma con i suoi numeri e le sue milestone.
type ProgramProject struct {
	ID            string  `json:"id"`
	Key           string  `json:"key"`
	Title         string  `json:"title"`
	State         string  `json:"state"`
	StateCategory string  `json:"state_category"`
	PM            *string `json:"project_manager"`
	// PMID distingue due project manager con lo stesso nome; non esce nella risposta.
	PMID string `json:"-"`
	// Mine: chi legge è project manager di questo progetto.
	Mine          bool               `json:"mine"`
	Progress      float64            `json:"progress"`
	Signal        string             `json:"signal"`
	Reasons       []string           `json:"reasons"`
	Start         *string            `json:"start"`
	End           *string            `json:"end"`
	BaselineStart *string            `json:"baseline_start"`
	BaselineEnd   *string            `json:"baseline_end"`
	VarianceDays  *int               `json:"variance_days"`
	WorkPackages  int                `json:"work_packages"`
	Late          int                `json:"late"`
	Conflicts     int                `json:"conflicts"`
	ClaimsPending int                `json:"claims_pending"`
	Milestones    []RoadmapMilestone `json:"milestones"`
	// Budget del progetto, solo a chi lo vede; senza l'elenco delle versioni.
	Budget *core.Budget `json:"budget"`
	// External: dipendenze da milestone di altri progetti, per la roadmap.
	External []core.CrossDep `json:"external"`
}

// ProgramView è la pagina del programma.
type ProgramView struct {
	Program  core.Ref         `json:"program"`
	State    string           `json:"state"`
	Numbers  numbers.Numbers  `json:"numbers"`
	Projects []ProgramProject `json:"projects"`
	// CanEdit: può mettere o togliere progetti dal programma.
	CanEdit bool `json:"can_edit"`
}

// ProgramSummary è un programma nell'elenco.
type ProgramSummary struct {
	ID            string        `json:"id"`
	Key           string        `json:"key"`
	Title         string        `json:"title"`
	State         string        `json:"state"`
	StateCategory string        `json:"state_category"`
	Projects      int           `json:"projects"`
	Progress      float64       `json:"progress"`
	Signal        string        `json:"signal"`
	Start         *string       `json:"start"`
	End           *string       `json:"end"`
	NextMilestone *core.ItemRef `json:"next_milestone"`
	Late          int           `json:"late"`
}

var signalRank = map[string]int{"none": 0, "green": 1, "amber": 2, "red": 3}

func (s *Service) program(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*engine.Element, error) {
	el, err := s.Eng.Get(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	if el.TypeKey != core.TypeProgram {
		return nil, engine.ErrNotFound
	}
	return el, nil
}

// programNumbers carica i progetti leggibili del programma e calcola i numeri aggregati: le voci
// di tutti i progetti in un solo piano per computeNumbers; il semaforo è il peggiore tra quello
// aggregato e quelli dei progetti (che vedono anche baseline e budget).
func (s *Service) programNumbers(ctx context.Context, tx pgx.Tx, actor engine.Actor, programID string, withBudget bool) (numbers.Numbers, []ProgramProject, error) {
	ids, err := suppliersql.New(tx).ProgramProjects(ctx, &programID)
	if err != nil {
		return numbers.Numbers{}, nil, err
	}
	st, err := s.GetSettings(ctx, tx)
	if err != nil {
		return numbers.Numbers{}, nil, err
	}
	merged := &core.Plan{Items: []core.Item{}, Phases: []core.Phase{}, Method: st.ProgressMethod,
		Tolerance: core.Tolerance{Days: st.ToleranceDays, BudgetPct: st.ToleranceBudgetPct}}
	merged.Project.ID = programID
	out := []ProgramProject{}
	var budgets []*core.Budget
	rows, err := s.projectRows(ctx, tx, actor, ids, withBudget)
	if err != nil {
		return numbers.Numbers{}, nil, err
	}
	for _, r := range rows {
		merged.Items = append(merged.Items, r.plan.Items...)
		if r.numbers.Budget != nil {
			budgets = append(budgets, r.numbers.Budget)
		}
		out = append(out, r.ProgramProject)
	}
	agg := numbers.ComputeNumbers(merged, plan.Today())
	agg.Budget = sumBudgets(budgets)
	for _, pp := range out {
		if signalRank[pp.Signal] > signalRank[agg.Signal] {
			agg.Signal = pp.Signal
		}
		for _, r := range pp.Reasons {
			if !strings.Contains(","+strings.Join(agg.Reasons, ",")+",", ","+r+",") {
				agg.Reasons = append(agg.Reasons, r)
			}
		}
	}
	return agg, out, nil
}

// projectRow è la riga della roadmap di un progetto con i suoi numeri e, se la legge chi l'ha caricata, il suo piano.
type projectRow struct {
	ProgramProject
	plan    *core.Plan
	numbers *numbers.Numbers
}

// projectRows carica i piani dei progetti che l'attore legge, con i suoi limiti, e ne fa le righe della roadmap:
// numeri, milestone e dipendenze da altri progetti. L'ordine è quello dell'elenco.
func (s *Service) projectRows(ctx context.Context, tx pgx.Tx, actor engine.Actor, ids []string, withBudget bool) ([]projectRow, error) {
	els, err := s.ReadableProjects(ctx, tx, actor, ids)
	if err != nil || len(els) == 0 {
		return nil, err
	}
	plans, err := s.LoadPlans(ctx, tx, els)
	if err != nil {
		return nil, err
	}
	rd := s.Reader(actor)
	if err := rd.LoadPlans(ctx, tx, plans); err != nil {
		return nil, err
	}
	for _, p := range plans {
		if err := s.LimitPlan(ctx, tx, actor, p, rd); err != nil {
			return nil, err
		}
	}
	list, err := s.NumbersOfEach(ctx, tx, actor, plans, withBudget)
	if err != nil {
		return nil, err
	}
	read := make([]string, len(els))
	for i, el := range els {
		read[i] = el.ID
	}
	managers, err := suppliersql.New(tx).ProjectManagers(ctx, suppliersql.ProjectManagersParams{ProjectIds: read, MemberID: sqlval.OptionalString(actor.MemberID)})
	if err != nil {
		return nil, err
	}
	byProject := make(map[string]suppliersql.ProjectManagersRow, len(managers))
	for _, m := range managers {
		byProject[m.ProjectID] = m
	}
	out := make([]projectRow, len(els))
	for i, el := range els {
		out[i] = projectRow{ProgramProject: rowOf(el, plans[i], list[i]), plan: plans[i], numbers: list[i]}
		if pm, ok := byProject[el.ID]; ok {
			out[i].PM, out[i].PMID, out[i].Mine = &pm.DisplayName, pm.ID, pm.Mine
		}
	}
	return out, nil
}

// rowOf mette nella riga ciò che viene dal piano e dai numeri del progetto.
func rowOf(el *engine.Element, p *core.Plan, n *numbers.Numbers) ProgramProject {
	pp := ProgramProject{ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, StateCategory: el.StateCategory,
		Progress: n.Progress, Signal: n.Signal, Reasons: n.Reasons, Start: n.Start, End: n.End, BaselineStart: n.BaselineStart,
		BaselineEnd: n.BaselineEnd, VarianceDays: n.VarianceDays, WorkPackages: n.WorkPackages, Late: len(n.Late),
		Conflicts: len(n.Conflicts), ClaimsPending: n.ClaimsPending, Milestones: []RoadmapMilestone{}, External: p.External}
	if n.Budget != nil {
		b := *n.Budget
		b.Budgets = nil
		pp.Budget = &b
	}
	if pp.Start == nil {
		pp.Start, pp.End = p.Project.Start, p.Project.End
	}
	late := map[string]int{}
	for _, l := range n.Late {
		late[l.ID] = l.DaysLate
	}
	for _, it := range p.Items {
		if it.Kind != core.TypeMilestone || it.StateCategory == "cancelled" {
			continue
		}
		pp.Milestones = append(pp.Milestones, RoadmapMilestone{ID: it.ID, Key: it.Key, Title: it.Title, Date: it.End,
			BaselineDate: it.BaselineEnd, StateCategory: it.StateCategory, Contractual: it.Contractual, DaysLate: late[it.ID], Restricted: it.Restricted})
	}
	return pp
}

// sumBudgets somma i budget dei progetti nella stessa valuta (nil se mancano o le valute differiscono).
func sumBudgets(bs []*core.Budget) *core.Budget {
	if len(bs) == 0 {
		return nil
	}
	out := &core.Budget{Currency: bs[0].Currency}
	add := func(dst **int64, v *int64) {
		if v == nil {
			return
		}
		t := *v
		if *dst != nil {
			t += **dst
		}
		*dst = &t
	}
	for _, b := range bs {
		if b.Currency != out.Currency {
			return nil
		}
		add(&out.ApprovedCents, b.ApprovedCents)
		add(&out.ForecastCents, b.ForecastCents)
		out.SpentCents += b.SpentCents
		out.CommittedCents += b.CommittedCents
	}
	return out
}

// Program restituisce la pagina del programma: numeri aggregati, progetti e roadmap.
func (s *Service) Program(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*ProgramView, error) {
	el, err := s.program(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	n, projects, err := s.programNumbers(ctx, tx, actor, el.ID, true)
	if err != nil {
		return nil, err
	}
	v := &ProgramView{Program: core.Ref{ID: el.ID, Key: el.Key, Title: el.Title}, State: el.State, Numbers: n, Projects: projects}
	if v.CanEdit, err = core.CanEditProgram(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	return v, nil
}

// Programs elenca i programmi (aperti, o anche i chiusi) con i numeri aggregati.
func (s *Service) Programs(ctx context.Context, tx pgx.Tx, actor engine.Actor, includeClosed bool) ([]ProgramSummary, error) {
	if !actor.HasSomewhere("element.read") {
		return nil, engine.ErrForbidden
	}
	ids, err := suppliersql.New(tx).Programs(ctx, includeClosed)
	if err != nil {
		return nil, err
	}
	out := []ProgramSummary{}
	for _, id := range ids {
		el, err := s.Eng.Get(ctx, tx, actor, id)
		if err != nil {
			continue
		}
		n, projects, err := s.programNumbers(ctx, tx, actor, el.ID, false)
		if err != nil {
			return nil, err
		}
		out = append(out, ProgramSummary{ID: el.ID, Key: el.Key, Title: el.Title, State: el.State, StateCategory: el.StateCategory,
			Projects: len(projects), Progress: n.Progress, Signal: n.Signal, Start: n.Start, End: n.End, NextMilestone: n.NextMilestone, Late: len(n.Late)})
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.ToLower(out[i].Title) < strings.ToLower(out[j].Title) })
	return out, nil
}

// ProgramInput crea un programma.
type ProgramInput struct {
	Title    string `json:"title"`
	BodyText string `json:"body_text"`
	UnitID   string `json:"unit_id"` // l'unità che ne risponde, facoltativa
}

// CreateProgram crea un programma (chi può scrivere gli elementi); chi lo crea ne è il program manager.
func (s *Service) CreateProgram(ctx context.Context, tx pgx.Tx, actor engine.Actor, in ProgramInput) (*engine.Element, error) {
	if !actor.Has("element.write") {
		return nil, engine.ErrForbidden
	}
	el, err := s.Eng.Create(ctx, tx, actor, engine.CreateInput{SpaceKey: core.SpaceKey, TypeKey: core.TypeProgram, Title: in.Title,
		BodyText: in.BodyText, UnitID: in.UnitID, DeferStart: true})
	if err != nil {
		return nil, err
	}
	if actor.MemberID != "" {
		if err := engine.SetStakeholder(ctx, tx, actor, el.ID, core.RoleProgramManager, actor.MemberID, "", false); err != nil {
			return nil, err
		}
	}
	return s.Eng.StartProcess(ctx, tx, actor, el)
}

// SetProgram mette il progetto in un programma ("" lo toglie). Serve poter pianificare il
// progetto oppure governare il programma.
func (s *Service) SetProgram(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectRef, programRef string) (*core.Ref, error) {
	proj, err := s.Project(ctx, tx, actor, projectRef)
	if err != nil {
		return nil, err
	}
	var prog *engine.Element
	if strings.TrimSpace(programRef) != "" {
		if prog, err = s.program(ctx, tx, actor, programRef); err != nil {
			if errors.Is(err, engine.ErrNotFound) {
				return nil, engine.NotFound("program", "program", "programma inesistente")
			}
			return nil, err
		}
	}
	ok, err := core.CanPlan(ctx, tx, actor, proj.ID)
	if err != nil {
		return nil, err
	}
	if !ok && prog != nil {
		if ok, err = core.CanEditProgram(ctx, tx, actor, prog.ID); err != nil {
			return nil, err
		}
	}
	if !ok {
		return nil, engine.ErrForbidden
	}
	var progID *string
	var out *core.Ref
	if prog != nil {
		progID = &prog.ID
		out = &core.Ref{ID: prog.ID, Key: prog.Key, Title: prog.Title}
	}
	if err := suppliersql.New(tx).SetProgram(ctx, suppliersql.SetProgramParams{ElementID: proj.ID, ProgramID: progID}); err != nil {
		return nil, err
	}
	if err := engine.AddActivity(ctx, tx, proj.ID, actor.MemberID, "plan", "program", struct {
		Program *string `json:"program"`
	}{progID}, nil); err != nil {
		return nil, err
	}
	if err := audit.AppendPayload(ctx, tx, audit.Event{Action: "projects.program", EntityType: core.TypeProject, EntityID: proj.ID,
		ActorAccountID: actor.AccountID, ActorMemberID: actor.MemberID, IP: actor.IP}, struct {
		ProgramID *string `json:"program_id"`
	}{progID}); err != nil {
		return nil, err
	}
	return out, nil
}
