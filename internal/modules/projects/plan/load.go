package plan

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/projects/core"
	"regia/internal/modules/projects/gates"
	"regia/internal/modules/projects/internal/changesql"
	"regia/internal/modules/projects/internal/itemssql"
	"regia/internal/modules/work"
	"regia/internal/platform/sqlval"
)

// Il piano si carica per un elenco di progetti: un progetto solo è un elenco di uno. Ogni lettura vale per tutti,
// quindi il portafoglio con cento progetti ne fa quante la pagina di un progetto.

// plans sono i piani che si stanno caricando insieme.
type plans struct {
	ids  []string
	list []*core.Plan
	byID map[string]*core.Plan
	// items trova la voce per id, in qualunque piano stia: si riempie quando tutte le voci sono state lette.
	items map[string]*core.Item
}

// workPackages percorre i work package di tutti i piani.
func (ps *plans) workPackages(fn func(*core.Item)) {
	for _, p := range ps.list {
		for i := range p.Items {
			if p.Items[i].Kind == core.TypeWorkPackage {
				fn(&p.Items[i])
			}
		}
	}
}

// LoadPlan legge fasi e voci del progetto e calcola l'avanzamento di ogni voce.
func (s *Service) LoadPlan(ctx context.Context, tx pgx.Tx, el *engine.Element) (*core.Plan, error) {
	list, err := s.LoadPlans(ctx, tx, []*engine.Element{el})
	if err != nil {
		return nil, err
	}
	return list[0], nil
}

// LoadPlans carica i piani dei progetti dell'elenco, nello stesso ordine.
func (s *Service) LoadPlans(ctx context.Context, tx pgx.Tx, els []*engine.Element) ([]*core.Plan, error) {
	if len(els) == 0 {
		return nil, nil
	}
	st, err := s.GetSettings(ctx, tx)
	if err != nil {
		return nil, err
	}
	ps := &plans{byID: map[string]*core.Plan{}, items: map[string]*core.Item{}}
	for _, el := range els {
		p := &core.Plan{Method: st.ProgressMethod, Tolerance: core.Tolerance{Days: st.ToleranceDays, BudgetPct: st.ToleranceBudgetPct},
			Phases: []core.Phase{}, Items: []core.Item{}, External: []core.CrossDep{}, Dependents: []core.CrossDep{}}
		h := &p.Project
		h.ID, h.Key, h.Title, h.State, h.StateCategory = el.ID, el.Key, el.Title, el.State, el.StateCategory
		h.Start, h.End = gates.DateStr(el.StartAt), gates.DateStr(el.DueAt)
		h.Template, h.Requests = "mixed", []core.RequestRef{}
		ps.ids, ps.list, ps.byID[el.ID] = append(ps.ids, el.ID), append(ps.list, p), p
	}
	for _, load := range []func(context.Context, pgx.Tx, *plans) error{
		loadHeads, loadPhases, loadItems, loadOffers, loadPlanEpics, loadBaseline, loadRemovals, loadSupplier, loadConflicts, loadDeps,
	} {
		if err := load(ctx, tx, ps); err != nil {
			return nil, err
		}
	}
	for _, p := range ps.list {
		computeItemProgress(p)
		ComputeItemVariance(p)
		computePhases(p)
	}
	return ps.list, nil
}

// loadHeads completa l'intestazione dei piani: modello, tolleranze, programma, richieste e scadenza.
func loadHeads(ctx context.Context, tx pgx.Tx, ps *plans) error {
	q := itemssql.New(tx)
	details, err := q.ProjectDetails(ctx, ps.ids)
	if err != nil {
		return err
	}
	for _, d := range details {
		p := ps.byID[d.ProjectID]
		h := &p.Project
		h.Template, h.Deadline = d.Template, gates.DateStr(d.Deadline)
		if d.ToleranceDays != nil {
			p.Tolerance.Days = int(*d.ToleranceDays)
			p.ProjectTolerance.Days = new(p.Tolerance.Days)
		}
		if d.ToleranceBudgetPct != nil {
			p.Tolerance.BudgetPct = *d.ToleranceBudgetPct
			p.ProjectTolerance.BudgetPct = d.ToleranceBudgetPct
		}
		if d.ProgramID != nil && d.ProgramRef != nil {
			h.Program = &core.Ref{ID: *d.ProgramID, Key: *d.ProgramRef, Title: sqlval.Deref(d.ProgramTitle)}
		}
	}
	requests, err := q.ProjectRequests(ctx, ps.ids)
	if err != nil {
		return err
	}
	for _, r := range requests {
		h := &ps.byID[r.ProjectID].Project
		h.Requests = append(h.Requests, core.RequestRef{ID: r.ID, Key: r.Ref, Title: r.Title, State: r.State, CarriesScope: r.CarriesRequestScope})
	}
	targets, err := q.RequestTargets(ctx, ps.ids)
	if err != nil {
		return err
	}
	for _, t := range targets {
		h := &ps.byID[t.ProjectID].Project
		switch {
		case t.Regulatory != nil:
			h.RequestTarget, h.RequestTargetKind = gates.DateStr(t.Regulatory), "regulatory"
		case t.Desired != nil:
			h.RequestTarget, h.RequestTargetKind = gates.DateStr(t.Desired), "desired"
		}
	}
	for _, p := range ps.list {
		h := &p.Project
		h.Target, h.TargetKind = h.RequestTarget, h.RequestTargetKind
		if h.Deadline != nil {
			h.Target, h.TargetKind = h.Deadline, "project"
		}
	}
	return nil
}

func loadPhases(ctx context.Context, tx pgx.Tx, ps *plans) error {
	phases, err := itemssql.New(tx).ListPhases(ctx, ps.ids)
	if err != nil {
		return err
	}
	for _, r := range phases {
		p := ps.byID[r.ProjectID]
		ph := core.Phase{
			ID: r.ID, Name: r.Name, Ordinal: int(r.Ordinal), GateEnabled: r.GateEnabled, GateStatus: r.GateStatus,
			GateRequestID: r.GateRequestID, GateFromModel: r.GateFromModel, Waiver: r.Waiver, GateContext: r.GateContext,
		}
		// Approvato senza una richiesta: nessuno l'ha firmato.
		if r.GateEnabled && r.GateStatus == "approved" && r.GateRequestID == nil && r.ClosedAt != nil {
			ph.GateOpenedAlone, ph.GateDecidedAt = true, r.ClosedAt
		}
		p.Phases = append(p.Phases, ph)
	}
	// Chi decide un cancello si legge solo per i cancelli già chiesti: pochi per progetto, nessuno nella maggior parte.
	for _, p := range ps.list {
		if err := gates.GateDetails(ctx, tx, p.Project.ID, p.Phases); err != nil {
			return err
		}
	}
	return nil
}

func loadItems(ctx context.Context, tx pgx.Tx, ps *plans) error {
	rows, err := itemssql.New(tx).ListItems(ctx, ps.ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		it, err := planItem(r)
		if err != nil {
			return err
		}
		p := ps.byID[r.ProjectID]
		p.Items = append(p.Items, it)
	}
	for _, p := range ps.list {
		for i := range p.Items {
			ps.items[p.Items[i].ID] = &p.Items[i]
		}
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

// loadOffers dice quali work package aspettano di essere proposti e quali aspettano risposta. Conta il posto
// della fase rispetto all'accettazione, non il nome: ogni organizzazione le chiama a modo suo.
func loadOffers(ctx context.Context, tx pgx.Tx, ps *plans) error {
	var before []string
	loaded := false
	var err error
	ps.workPackages(func(it *core.Item) {
		if !loaded && err == nil {
			loaded = true
			var t *engine.TypeInfo
			if t, err = engine.LoadType(ctx, tx, core.TypeWorkPackage); err == nil {
				before = engine.BeforeMeaning(t.States, engine.MeaningAccepted)
			}
		}
		at := slices.IndexFunc(before, func(n string) bool { return strings.EqualFold(n, it.State) })
		switch {
		case at < 0:
		case at > 0 && at == len(before)-1:
			it.Offer = "proposed"
		default:
			it.Offer = "to_propose"
		}
	})
	return err
}

// loadPlanEpics lega ai work package i loro epic e, per quelli agili, ne calcola l'avanzamento.
func loadPlanEpics(ctx context.Context, tx pgx.Tx, ps *plans) error {
	var ids []string
	ps.workPackages(func(it *core.Item) { ids = append(ids, it.ID) })
	epics, err := work.EpicsOfWorkPackages(ctx, tx, ids)
	if err != nil {
		return err
	}
	agile := map[string][]string{}
	var all []string
	ps.workPackages(func(it *core.Item) {
		it.EpicIDs = epics[it.ID]
		if len(it.EpicIDs) > 0 && it.Mode != nil && *it.Mode == core.ModeAgile {
			agile[it.ID] = it.EpicIDs
			all = append(all, it.EpicIDs...)
		}
	})
	if len(agile) == 0 {
		return nil
	}
	progress, err := work.ProgressOfEach(ctx, tx, agile)
	if err != nil {
		return err
	}
	rows, err := itemssql.New(tx).VisibleEpics(ctx, all)
	if err != nil {
		return err
	}
	for id, own := range agile {
		it, pr := ps.items[id], progress[id]
		it.EpicProgress = &pr
		for _, r := range rows {
			if slices.Contains(own, r.ID) {
				it.Epics = append(it.Epics, core.Ref{ID: r.ID, Key: r.Ref, Title: r.Title})
			}
		}
	}
	return nil
}

// loadRemovals segna le voci che una variazione aperta chiede di togliere.
func loadRemovals(ctx context.Context, tx pgx.Tx, ps *plans) error {
	rows, err := changesql.New(tx).PendingRemovals(ctx, ps.ids)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if it := ps.items[r.ItemID]; it != nil {
			it.RemovalAsked = r.ChangeKey
		}
	}
	return nil
}
