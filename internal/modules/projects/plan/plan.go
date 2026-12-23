package plan

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/modules/work"
	"regia/internal/platform/sqlval"
)

// Today è oggi in UTC, a mezzanotte.
func Today() time.Time { return time.Now().UTC().Truncate(24 * time.Hour) }

// GetPlan restituisce il piano del progetto.
func (s *Service) GetPlan(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref string) (*core.Plan, error) {
	el, err := s.Project(ctx, tx, actor, ref)
	if err != nil {
		return nil, err
	}
	p, err := s.LoadPlan(ctx, tx, el)
	if err != nil {
		return nil, err
	}
	if err := s.OpenGateBody(ctx, tx, actor, el, p); err != nil {
		return nil, err
	}
	if err := s.LimitPlan(ctx, tx, actor, p, nil); err != nil {
		return nil, err
	}
	if p.CanEdit, err = core.CanPlan(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	if p.CanAskChange = p.CanEdit; !p.CanAskChange {
		if p.CanAskChange, err = FollowsAPart(ctx, tx, actor, el.ID); err != nil {
			return nil, err
		}
	}
	if p.CanEditTolerance, err = CanEditTolerance(ctx, tx, actor, el.ID); err != nil {
		return nil, err
	}
	return p, nil
}

// LoadPlanByItem carica il piano del progetto di una voce (nil se non è una voce di piano).
func (s *Service) LoadPlanByItem(ctx context.Context, tx pgx.Tx, itemID string) (*core.Plan, error) {
	projectID, err := itemssql.New(tx).PlanByItem(ctx, &itemID)
	if errors.Is(err, pgx.ErrNoRows) || projectID == "" {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	el, err := s.Eng.Get(ctx, tx, engine.Actor{Permissions: []string{"element.read"}}, projectID)
	if err != nil {
		return nil, err
	}
	return s.LoadPlan(ctx, tx, el)
}

func loadPlanHead(ctx context.Context, q *itemssql.Queries, p *core.Plan) error {
	h := &p.Project
	details, err := q.ProjectDetails(ctx, h.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		details.Template = "mixed"
	} else if err != nil {
		return err
	}
	h.Template, h.Deadline = details.Template, gates.DateStr(details.Deadline)
	if details.ToleranceDays != nil {
		p.Tolerance.Days = int(*details.ToleranceDays)
		p.ProjectTolerance.Days = new(p.Tolerance.Days)
	}
	if details.ToleranceBudgetPct != nil {
		p.Tolerance.BudgetPct = *details.ToleranceBudgetPct
		p.ProjectTolerance.BudgetPct = details.ToleranceBudgetPct
	}
	if details.ProgramID != nil && details.ProgramRef != nil {
		h.Program = &core.Ref{ID: *details.ProgramID, Key: *details.ProgramRef, Title: sqlval.Deref(details.ProgramTitle)}
	}
	requests, err := q.ProjectRequests(ctx, h.ID)
	if err != nil {
		return err
	}
	h.Requests = make([]core.RequestRef, len(requests))
	for i, r := range requests {
		h.Requests[i] = core.RequestRef{ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State}
	}
	targets, err := q.RequestTargets(ctx, h.ID)
	if err != nil {
		return err
	}
	switch {
	case targets.Regulatory != nil:
		h.RequestTarget, h.RequestTargetKind = gates.DateStr(targets.Regulatory), "regulatory"
	case targets.Desired != nil:
		h.RequestTarget, h.RequestTargetKind = gates.DateStr(targets.Desired), "desired"
	}
	h.Target, h.TargetKind = h.RequestTarget, h.RequestTargetKind
	if h.Deadline != nil {
		h.Target, h.TargetKind = h.Deadline, "project"
	}
	return nil
}

func planItem(r itemssql.ListItemsRow) (core.Item, error) {
	it := core.Item{
		ID: r.ID, Key: r.Ref, Title: r.Title, Kind: r.Kind, PhaseID: r.PhaseID, ParentID: r.ParentID,
		State: r.State, StateCategory: r.StateCategory, Start: gates.DateStr(r.StartAt), End: gates.DateStr(r.DueAt),
		Mode: r.DeliveryMode, TeamID: r.TeamID, Team: r.Team, ApplicationID: r.ApplicationID, Application: r.Application,
		SupplierID: r.SupplierID, Supplier: r.Supplier, AssigneeID: r.AssigneeID, Assignee: r.Assignee,
		EffortDays: r.EffortDays, Weight: r.Weight, Contractual: r.Contractual, Declared: r.Declared,
		Capacity: r.Capacity, Epics: []core.Ref{},
	}
	if r.ImpactID != nil && r.ImpactRef != nil {
		it.Impact = &core.Ref{ID: *r.ImpactID, Key: *r.ImpactRef, Title: sqlval.Deref(r.ImpactTitle)}
	}
	if r.ActivityPercent != nil {
		it.Declared = r.ActivityPercent
	}
	if err := json.Unmarshal(r.Deps, &it.Deps); err != nil {
		return core.Item{}, err
	}
	return it, nil
}

// LoadPlan legge fasi e voci del progetto e calcola l'avanzamento di ogni voce.
func (s *Service) LoadPlan(ctx context.Context, tx pgx.Tx, el *engine.Element) (*core.Plan, error) {
	p := &core.Plan{}
	h := &p.Project
	h.ID, h.Key, h.Title, h.State, h.StateCategory = el.ID, el.Key, el.Title, el.State, el.StateCategory
	h.Start, h.End = gates.DateStr(el.StartAt), gates.DateStr(el.DueAt)
	st, err := s.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	p.Method = st.ProgressMethod
	p.Tolerance = core.Tolerance{Days: st.ToleranceDays, BudgetPct: st.ToleranceBudgetPct}
	q := itemssql.New(tx)
	if err := loadPlanHead(ctx, q, p); err != nil {
		return nil, err
	}
	phases, err := q.ListPhases(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	p.Phases = make([]core.Phase, len(phases))
	for i, r := range phases {
		p.Phases[i] = core.Phase{
			ID: r.ID, Name: r.Name, Ordinal: int(r.Ordinal), GateEnabled: r.GateEnabled, GateStatus: r.GateStatus,
			GateRequestID: r.GateRequestID, GateFromModel: r.GateFromModel, Waiver: r.Waiver, GateContext: r.GateContext,
		}
	}
	if err := gates.GateDetails(ctx, tx, el.ID, p.Phases); err != nil {
		return nil, err
	}
	rows, err := q.ListItems(ctx, el.ID)
	if err != nil {
		return nil, err
	}
	p.Items = make([]core.Item, len(rows))
	for i, r := range rows {
		if p.Items[i], err = planItem(r); err != nil {
			return nil, err
		}
	}
	if err := loadOffers(ctx, tx, p); err != nil {
		return nil, err
	}
	if err := loadPlanEpics(ctx, tx, p); err != nil {
		return nil, err
	}
	if err := loadBaseline(ctx, tx, p); err != nil {
		return nil, err
	}
	if err := loadSupplier(ctx, tx, p); err != nil {
		return nil, err
	}
	if err := loadConflicts(ctx, tx, p); err != nil {
		return nil, err
	}
	if err := loadDeps(ctx, tx, p); err != nil {
		return nil, err
	}
	computeItemProgress(p)
	ComputeItemVariance(p)
	computePhases(p)
	return p, nil
}

// loadOffers dice quali work package aspettano di essere proposti e quali aspettano risposta. Conta il posto
// della fase rispetto all'accettazione, non il nome: ogni organizzazione le chiama a modo suo.
func loadOffers(ctx context.Context, tx pgx.Tx, p *core.Plan) error {
	if !slices.ContainsFunc(p.Items, func(it core.Item) bool { return it.Kind == core.TypeWorkPackage }) {
		return nil
	}
	t, err := engine.LoadType(ctx, tx, core.TypeWorkPackage)
	if err != nil {
		return err
	}
	before := engine.BeforeMeaning(t.States, engine.MeaningAccepted)
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != core.TypeWorkPackage {
			continue
		}
		at := slices.IndexFunc(before, func(n string) bool { return strings.EqualFold(n, it.State) })
		switch {
		case at < 0:
		case at > 0 && at == len(before)-1:
			it.Offer = "proposed"
		default:
			it.Offer = "to_propose"
		}
	}
	return nil
}

func loadPlanEpics(ctx context.Context, tx pgx.Tx, p *core.Plan) error {
	for i := range p.Items {
		it := &p.Items[i]
		if it.Kind != core.TypeWorkPackage || it.Mode == nil || *it.Mode != core.ModeAgile {
			continue
		}
		ids, err := work.EpicsOfWorkPackage(ctx, tx, it.ID)
		if err != nil {
			return err
		}
		if len(ids) == 0 {
			continue
		}
		pr, err := work.ProgressOf(ctx, tx, ids)
		if err != nil {
			return err
		}
		it.EpicProgress = &pr
		rows, err := itemssql.New(tx).VisibleEpics(ctx, ids)
		if err != nil {
			return err
		}
		it.Epics = make([]core.Ref, len(rows))
		for j, r := range rows {
			it.Epics[j] = core.Ref{ID: r.ID, Key: r.Ref, Title: r.Title}
		}
	}
	return nil
}

// Round1 arrotonda a una cifra decimale.
func Round1(v float64) float64 { return math.Round(v*10) / 10 }
