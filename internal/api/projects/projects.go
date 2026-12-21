package projects

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"

	pgx "github.com/jackc/pgx/v5"

	reporthttp "regia/internal/api/report"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/demand"
	"regia/internal/modules/planning"
	"regia/internal/modules/projects"
	"regia/internal/modules/report"
	"regia/internal/modules/risk"
	"regia/internal/platform/auth"
)

// ProjectsInit collega al motore le regole tra richiesta e progetto e integra budget, lavoro e avanzamento.
func (s *Server) ProjectsInit() {
	if s.Engine == nil {
		return
	}
	s.Projects = projects.Register(s.Engine, s.Approvals)
	// Regole tra richiesta e progetto: eventi «linked:», create_project, register_in_portfolio, planned_cost.
	s.Projects.RegisterLinkedRules(s.retroRequest())
	s.Projects.Budget = s.projectBudget
	s.Projects.Epic = func(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpRef string) (*engine.Element, error) {
		return s.Work.CreateEpicFor(ctx, tx, actor, wpRef)
	}
	// Passo 5: il budget approvato (o la previsione, o un trasferimento) ricontrolla le tolleranze del
	// progetto; lo status report del progetto parte dai suoi numeri.
	if s.Finance != nil {
		s.Finance.Changed = s.Projects.BudgetChanged
	}
	if s.Report != nil {
		s.Report.ProjectSnapshot = s.projectStatusSnapshot
		s.Report.ProjectBudgetVisible = s.Projects.BudgetVisibleTo
		// Il portale mostra a chi segue la richiesta l'avanzamento del progetto che ne è nato.
		s.Report.PortalProject = func(ctx context.Context, tx pgx.Tx, requestID string) (any, string, error) {
			pp, err := s.Projects.PortalProgress(ctx, tx, requestID)
			if err != nil || pp == nil {
				return nil, "", err
			}
			return pp, pp.ID, nil
		}
	}
}

// retroRequest dà ai progetti il modo di creare la richiesta d'origine di un progetto nato senza (azione
// register_in_portfolio); nil se il modulo della domanda non c'è.
func (s *Server) retroRequest() projects.RetroRequestFunc {
	if s.Demand == nil {
		return nil
	}
	return func(ctx context.Context, tx pgx.Tx, actor engine.Actor, in projects.RetroRequest) (*engine.Element, error) {
		req := demand.NewRequest{Title: in.Title, Description: in.Description, SponsorID: in.SponsorID}
		if in.UnitID != "" {
			req.RequestingUnitID = &in.UnitID
		}
		return s.Demand.Create(ctx, tx, actor, req)
	}
}

// projectBudget è il budget del progetto: i totali della finanza sul progetto e sulle
// richieste confluite. nil se non c'è nulla: nessun budget, nessun costo.
func (s *Server) projectBudget(ctx context.Context, tx pgx.Tx, actor engine.Actor, projectID string, requestIDs []string) (*projects.Budget, error) {
	if s.Finance == nil {
		return nil, nil
	}
	t, err := s.Finance.ProjectTotals(ctx, tx, actor, projectID, requestIDs)
	if err != nil {
		return nil, err
	}
	if len(t.Budgets) == 0 && t.ActualCents == 0 && t.CommittedCents == 0 {
		return nil, nil
	}
	out := &projects.Budget{Currency: t.Currency, ApprovedCents: t.ApprovedCents, PendingCents: t.PendingCents, SpentCents: t.ActualCents,
		CommittedCents: t.CommittedCents, ForecastCents: t.ForecastCents, ConsumptionPct: t.ConsumptionPct, ExposurePct: t.ExposurePct,
		OverrunCents: t.OverrunCents, Budgets: []projects.BudgetRef{}}
	if out.ExposurePct != nil {
		v := math.Round(*out.ExposurePct*10) / 10
		out.ExposurePct = &v
	}
	if out.ConsumptionPct != nil {
		v := math.Round(*out.ConsumptionPct*10) / 10
		out.ConsumptionPct = &v
	}
	for _, b := range t.Budgets {
		out.Budgets = append(out.Budgets, projects.BudgetRef{ID: b.ID, ElementKey: b.ElementKey, FiscalYear: b.FiscalYear, Kind: b.Kind,
			Version: b.Version, Status: b.Status, TotalCents: b.TotalCents})
	}
	return out, nil
}

// projectStatusSnapshot fotografa i numeri del progetto per lo status report: gli stessi
// della Panoramica, con gli occhi di chi scrive il report.
func (s *Server) projectStatusSnapshot(ctx context.Context, tx pgx.Tx, actor engine.Actor, el *engine.Element, asOf time.Time) (*report.Snapshot, error) {
	n, p, err := s.Projects.Numbers(ctx, tx, actor, el.ID)
	if err != nil {
		return nil, err
	}
	sn := &report.Snapshot{}
	sc := &sn.Schedule
	sc.Start, sc.End = n.Start, n.End
	switch n.TargetKind {
	case "regulatory", "project": // la scadenza del progetto vale come scadenza
		sc.Deadline = n.Target
	case "desired":
		sc.DesiredDate = n.Target
	}
	sc.Tasks, sc.TasksDone = n.WorkPackages, n.WorkPackagesDone
	sc.Late = []report.TaskRef{}
	for _, it := range p.Items {
		if it.Kind == projects.TypeWorkPackage && it.StateCategory != "cancelled" && it.Start != nil && it.End != nil {
			sc.TasksScheduled++
		}
	}
	for _, l := range n.Late {
		if l.Kind != projects.TypeWorkPackage {
			continue
		}
		sc.TasksLate++
		sc.Late = append(sc.Late, report.TaskRef{ID: l.ID, Key: l.Key, Application: l.Title, Team: l.Team, End: l.Date})
	}
	actual := n.Progress
	sc.ActualPct = &actual
	sc.PlannedPct = projects.PlannedPct(p, asOf)
	if sc.PlannedPct == nil {
		zero := 0.0
		sc.PlannedPct = &zero
	}
	if b := n.Budget; b != nil {
		sn.Cost = report.CostData{Currency: b.Currency, ApprovedCents: b.ApprovedCents, ActualCents: b.SpentCents,
			CommittedCents: b.CommittedCents, ForecastCents: b.ForecastCents, ConsumptionPct: b.ConsumptionPct}
	} else if !n.BudgetVisible {
		sn.Cost.Hidden = true
	}
	conv := func(refs []projects.ItemRef) []report.ProjRef {
		out := make([]report.ProjRef, 0, len(refs))
		for _, r := range refs {
			out = append(out, report.ProjRef{ID: r.ID, Key: r.Key, Title: r.Title, Kind: r.Kind, Date: r.Date, DaysLate: r.DaysLate, Restricted: r.Restricted})
		}
		return out
	}
	pd := &report.ProjectData{Signal: n.Signal, Reasons: n.Reasons, Progress: n.Progress, WorkPackages: n.WorkPackages,
		WorkPackagesDone: n.WorkPackagesDone, Milestones: n.Milestones, MilestonesDone: n.MilestonesDone, Baseline: n.Baseline,
		BaselineEnd: n.BaselineEnd, VarianceDays: n.VarianceDays, VariancePct: n.VariancePct, BudgetVariancePct: n.BudgetVariancePct,
		ToleranceDays: n.Tolerance.Days, ToleranceBudget: n.Tolerance.BudgetPct, Target: n.Target, TargetKind: n.TargetKind,
		MarginDays: n.MarginDays, Late: conv(n.Late), OverTolerance: conv(n.OverTolerance), ScopeAdded: conv(n.ScopeAdded),
		ScopeRemoved: conv(n.ScopeRemoved), Blocked: len(n.Blocked), ClaimsPending: n.ClaimsPending, Conflicts: len(n.Conflicts),
		OpenChanges: n.OpenChangeRequests, Risks: conv(n.Risks), MissingRoles: []string{}}
	if n.NextMilestone != nil {
		nm := conv([]projects.ItemRef{*n.NextMilestone})[0]
		pd.NextMilestone = &nm
	}
	for _, r := range n.MissingRoles {
		pd.MissingRoles = append(pd.MissingRoles, r.Name)
	}
	sn.Project = pd
	return sn, nil
}

func (s *Server) projectRoutes(mux *http.ServeMux) {
	b := "/api/v1/projects"
	// Voci e fasi hanno prefissi propri: /projects/items/{id} si sovrapporrebbe a /projects/{ref}/plan.
	it, ph := "/api/v1/plan-items", "/api/v1/plan-phases"
	mux.HandleFunc("GET "+b, shared.InTenant(s.listProjects))
	mux.HandleFunc("POST "+b, shared.InTenant(s.createProject))
	mux.HandleFunc("POST "+b+"/brief", shared.InTenant(s.importProjectBrief))
	mux.HandleFunc("GET "+b+"/{ref}/briefs", shared.InTenant(s.projectBriefHistory))
	mux.HandleFunc("GET "+b+"/settings", shared.InTenant(s.projectSettings))
	mux.HandleFunc("PUT "+b+"/settings", shared.InTenant(s.saveProjectSettings))
	mux.HandleFunc("GET "+it+"/{id}", shared.InTenant(s.planItem))
	mux.HandleFunc("PATCH "+it+"/{id}", shared.InTenant(s.updatePlanItem))
	mux.HandleFunc("DELETE "+it+"/{id}", shared.InTenant(s.deletePlanItem))
	mux.HandleFunc("PUT "+it+"/{id}/schedule", shared.InTenant(s.schedulePlanItem))
	mux.HandleFunc("PUT "+it+"/{id}/dependencies", shared.InTenant(s.planItemDeps))
	// La parte del progetto: chi la segue, stima di costo, quota di budget e consumato (modules/projects/part.go).
	mux.HandleFunc("GET "+b+"/{ref}/impact-links", shared.InTenant(s.projectTrace))
	mux.HandleFunc("PUT "+b+"/{ref}/impact-links", shared.InTenant(s.projectTrace))
	mux.HandleFunc("GET "+b+"/{ref}/parts", shared.InTenant(s.projectParts))
	mux.HandleFunc("GET "+it+"/{id}/part", shared.InTenant(s.planItemPart))
	mux.HandleFunc("PUT "+it+"/{id}/part", shared.InTenant(s.setPlanItemPart))
	mux.HandleFunc("GET "+it+"/{id}/part/board", shared.InTenant(s.planItemPartBoard))
	mux.HandleFunc("GET /api/v1/project-parts/mine", shared.InTenant(s.myProjectParts))
	mux.HandleFunc("GET "+it+"/{id}/progress", shared.InTenant(s.planItemProgress))
	mux.HandleFunc("POST "+it+"/{id}/progress", shared.InTenant(s.recordPlanProgress))
	mux.HandleFunc("POST "+it+"/{id}/epic", shared.InTenant(s.planItemEpic))
	mux.HandleFunc("PATCH "+ph+"/{id}", shared.InTenant(s.updatePhase))
	mux.HandleFunc("DELETE "+ph+"/{id}", shared.InTenant(s.deletePhase))
	mux.HandleFunc("POST "+ph+"/{id}/gate", shared.InTenant(s.requestGate))
	mux.HandleFunc("POST "+ph+"/{id}/waiver", shared.InTenant(s.phaseWaiver))
	// Passo 3: baseline e change request.
	bl, cr := "/api/v1/plan-baselines", "/api/v1/change-requests"
	mux.HandleFunc("GET "+b+"/{ref}/baselines", shared.InTenant(s.projectBaselines))
	mux.HandleFunc("POST "+b+"/{ref}/baselines", shared.InTenant(s.createBaseline))
	mux.HandleFunc("GET "+bl+"/{id}", shared.InTenant(s.planBaseline))
	mux.HandleFunc("GET "+b+"/{ref}/change-requests", shared.InTenant(s.projectChangeRequests))
	mux.HandleFunc("POST "+b+"/{ref}/change-requests", shared.InTenant(s.createChangeRequest))
	mux.HandleFunc("GET "+cr+"/{id}", shared.InTenant(s.changeRequest))
	mux.HandleFunc("POST "+cr+"/{id}/submit", shared.InTenant(s.submitChangeRequest))
	mux.HandleFunc("POST "+cr+"/{id}/withdraw", shared.InTenant(s.withdrawChangeRequest))
	// Passo 5: tolleranze del progetto, «In arrivo dai progetti», status report del progetto.
	mux.HandleFunc("PUT "+b+"/{ref}/tolerance", shared.InTenant(s.setProjectTolerance))
	mux.HandleFunc("GET "+b+"/incoming", shared.InTenant(s.incomingWork))
	// Passo 6: mappa dei semafori e roadmap di portafoglio, progetti sull'applicazione, dipendenze
	// tra progetti, contratti del registro ICT collegabili al work package.
	mux.HandleFunc("GET "+b+"/portfolio", shared.InTenant(s.projectPortfolio))
	mux.HandleFunc("GET "+b+"/by-application", shared.InTenant(s.applicationProjects))
	mux.HandleFunc("GET "+b+"/{ref}/dependency-candidates", shared.InTenant(s.dependencyCandidates))
	mux.HandleFunc("POST "+b+"/{ref}/dependencies", shared.InTenant(s.createCrossDep))
	mux.HandleFunc("DELETE "+b+"/{ref}/dependencies/{id}", shared.InTenant(s.deleteCrossDep))
	mux.HandleFunc("GET "+it+"/{id}/contracts", shared.InTenant(s.planItemContracts))
	reporthttp.RegisterProjects(mux, s.State)
	// Passo 4: fornitori (contratto, SAL, deliverable) e programmi.
	pc, dl, pg := "/api/v1/progress-claims", "/api/v1/deliverables", "/api/v1/programs"
	mux.HandleFunc("GET "+it+"/{id}/supplier", shared.InTenant(s.planItemSupplier))
	mux.HandleFunc("PUT "+it+"/{id}/supplier", shared.InTenant(s.updatePlanItemSupplier))
	mux.HandleFunc("POST "+it+"/{id}/claims", shared.InTenant(s.createClaim))
	mux.HandleFunc("POST "+pc+"/{id}/decision", shared.InTenant(s.decideClaim))
	mux.HandleFunc("POST "+it+"/{id}/deliverables", shared.InTenant(s.createDeliverable))
	mux.HandleFunc("POST "+dl+"/{id}/deliver", shared.InTenant(s.deliverDeliverable))
	mux.HandleFunc("POST "+dl+"/{id}/decision", shared.InTenant(s.decideDeliverable))
	mux.HandleFunc("GET "+pg, shared.InTenant(s.listPrograms))
	mux.HandleFunc("POST "+pg, shared.InTenant(s.createProgram))
	mux.HandleFunc("GET "+pg+"/{ref}", shared.InTenant(s.programView))
	mux.HandleFunc("PUT "+b+"/{ref}/program", shared.InTenant(s.setProjectProgram))
	mux.HandleFunc("GET "+b+"/{ref}/plan", shared.InTenant(s.projectPlan))
	mux.HandleFunc("POST "+b+"/{ref}/plan/scenario", shared.InTenant(s.projectScenario))
	mux.HandleFunc("POST "+b+"/{ref}/plan/suggest", shared.InTenant(s.suggestProjectPlan))
	mux.HandleFunc("GET "+b+"/{ref}/overview", shared.InTenant(s.projectOverview))
	mux.HandleFunc("POST "+b+"/{ref}/documentation-sheet", shared.InTenant(s.projectDocumentationSheet))
	mux.HandleFunc("POST "+b+"/{ref}/plan/auto", shared.InTenant(s.projectAutoPlan))
	mux.HandleFunc("POST "+b+"/{ref}/items", shared.InTenant(s.createPlanItem))
	mux.HandleFunc("POST "+b+"/{ref}/phases", shared.InTenant(s.createPhase))
	mux.HandleFunc("POST "+b+"/{ref}/requests", shared.InTenant(s.attachRequest))
	// Correzioni di progetti e fornitori: projects_amendments.go.
	s.projectFixRoutes(mux)
	s.projectManageRoutes(mux)
	s.projectHeldRoutes(mux)
	s.projectTrancheRoutes(mux) // budget a tranche (projects_tranche.go)
	// La richiesta: il suo progetto (o se può diventarlo) e «Crea il progetto».
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/project", shared.InTenant(s.requestProject))
	mux.HandleFunc("POST /api/v1/demand/requests/{ref}/project", shared.InTenant(s.projectFromRequest))
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		limit, offset := shared.PageParams(r)
		if limit == 0 || limit > 200 {
			limit = 200
		}
		items, err := s.Projects.ListPage(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("closed") == "true", r.URL.Query().Get("q"), limit+1, offset, r.URL.Query().Get("program"))
		more := len(items) > limit
		if more {
			items = items[:limit]
		}
		return map[string]any{"items": items, "more": more}, err
	})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ProjectInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Projects.CreateProject(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) projectSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Settings, error) {
		return s.Projects.SettingsFor(r.Context(), tx, shared.ActorOf(r, p))
	})
}

func (s *Server) saveProjectSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.SettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Settings, error) {
		return s.Projects.SaveSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) projectPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.Projects.GetPlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// projectOverview è la Panoramica del PM: i numeri del progetto con il suo piano.
func (s *Server) projectOverview(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		n, plan, err := s.Projects.Numbers(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		if err != nil {
			return nil, err
		}
		canRisks, err := risk.CanLinkToProject(r.Context(), tx, shared.ActorOf(r, p), &engine.Element{ID: plan.Project.ID, TypeKey: projects.TypeProject})
		if err != nil {
			return nil, err
		}
		return map[string]any{"numbers": n, "project": plan.Project, "phases": plan.Phases, "can_edit": plan.CanEdit, "can_link_risks": canRisks}, nil
	})
}

func (s *Server) projectAutoPlan(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Replan bool   `json:"replan"`
		From   string `json:"from"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ch, err := s.Projects.AutoPlan(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Replan, in.From)
		return map[string]any{"changes": ch}, err
	})
}

func (s *Server) createPlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ItemInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.CreateItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) planItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.ItemView(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) updatePlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ItemPatch
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.UpdateItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deletePlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Projects.DeleteItem(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) schedulePlanItem(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Start   string `json:"start"`
		End     string `json:"end"`
		Cascade *bool  `json:"cascade"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	cascade := in.Cascade == nil || *in.Cascade
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ch, err := s.Projects.Schedule(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Start, in.End, cascade)
		if ch == nil {
			ch = []planning.Change{}
		}
		return map[string]any{"changes": ch}, err
	})
}

func (s *Server) planItemDeps(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Deps []projects.DepInput `json:"depends_on"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.SetDependencies(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Deps)
	})
}

func (s *Server) planItemProgress(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.ProgressHistory(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) recordPlanProgress(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ProgressInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ItemView, error) {
		return s.Projects.RecordProgress(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// planItemEpic crea l'epic del work package agile sulla board del team (create_epic).
func (s *Server) planItemEpic(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Projects.Epic(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) createPhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.CreatePhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) updatePhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.UpdatePhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deletePhase(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (any, error) {
		return nil, s.Projects.DeletePhase(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) phaseWaiver(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.PhaseInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.RequestWaiver(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

func (s *Server) requestGate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.RequestGate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// attachRequest fa confluire un'altra richiesta approvata nel progetto.
func (s *Server) attachRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Request string `json:"request"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		el, _, err := s.Projects.FromRequest(r.Context(), tx, shared.ActorOf(r, p), in.Request, r.PathValue("ref"))
		return el, err
	})
}

func (s *Server) requestProject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ref, approved, err := s.Projects.ProjectOfRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		if err != nil || ref == nil {
			return map[string]any{"project": ref, "approved": approved, "cancelled": false}, err
		}
		// Annullato: la richiesta non lo presenta più come il progetto che la porta avanti.
		_, cat, err := s.Engine.MeaningOfElement(r.Context(), tx, ref.ID)
		return map[string]any{"project": ref, "approved": approved, "cancelled": cat == "cancelled"}, err
	})
}

func (s *Server) projectFromRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	// Il corpo è facoltativo: il PM e il referente di business scelti in «Crea il progetto».
	var roles projects.RequestRoles
	if r.ContentLength != 0 && !shared.DecodeJSON(w, r, &roles) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		el, created, err := s.Projects.FromRequestWithRoles(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), roles)
		if err != nil {
			return nil, err
		}
		return map[string]any{"project": el, "created": created}, nil
	})
}

func (s *Server) projectBaselines(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.Baselines(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

// createBaseline fissa la prima baseline del piano (le altre nascono dalle change request).
func (s *Server) createBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.Baseline, error) {
		return s.Projects.CreateBaseline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Note)
	})
}

func (s *Server) planBaseline(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Baseline, error) {
		return s.Projects.GetBaseline(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) projectChangeRequests(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.ChangeRequests(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) createChangeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ChangeRequestInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.CreateChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) changeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.ChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) submitChangeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Reason string `json:"reason"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.SubmitChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Reason)
	})
}

func (s *Server) withdrawChangeRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.ChangeRequest, error) {
		return s.Projects.WithdrawChangeRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) planItemSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.Supplier(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

func (s *Server) updatePlanItemSupplier(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.SupplierInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.UpdateSupplier(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// createClaim dichiara un SAL del work package del fornitore.
func (s *Server) createClaim(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ClaimInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.CreateClaim(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

type decisionInput struct {
	Outcome string `json:"outcome"` // accepted | rejected
	Note    string `json:"note"`
}

func (s *Server) decideClaim(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in decisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.DecideClaim(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Outcome, in.Note)
	})
}

func (s *Server) createDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.DeliverableInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.CreateDeliverable(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

func (s *Server) deliverDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Note string `json:"note"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.Deliver(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Note)
	})
}

func (s *Server) decideDeliverable(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in decisionInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.SupplierView, error) {
		return s.Projects.DecideDeliverable(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in.Outcome, in.Note)
	})
}

func (s *Server) listPrograms(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.Programs(r.Context(), tx, shared.ActorOf(r, p), r.URL.Query().Get("closed") == "true")
		return map[string]any{"items": items}, err
	})
}

func (s *Server) createProgram(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ProgramInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Projects.CreateProgram(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

func (s *Server) programView(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.ProgramView, error) {
		return s.Projects.Program(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// setProjectProgram mette il progetto in un programma (program vuoto lo toglie).
func (s *Server) setProjectProgram(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Program string `json:"program"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		ref, err := s.Projects.SetProgram(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in.Program)
		return map[string]any{"program": ref}, err
	})
}

func (s *Server) setProjectTolerance(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ToleranceInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.Projects.SetTolerance(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) incomingWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	weeks, _ := strconv.Atoi(q.Get("weeks"))
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Incoming, error) {
		return s.Projects.IncomingWork(r.Context(), tx, shared.ActorOf(r, p), projects.IncomingInput{Team: q.Get("team"), Space: q.Get("space"), Weeks: weeks})
	})
}

func (s *Server) projectPortfolio(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	closed := r.URL.Query().Get("closed") == "true"
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Portfolio, error) {
		return s.Projects.Portfolio(r.Context(), tx, shared.ActorOf(r, p), closed)
	})
}

func (s *Server) applicationProjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	app := r.URL.Query().Get("app")
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.AppProjects, error) {
		return s.Projects.ApplicationProjects(r.Context(), tx, shared.ActorOf(r, p), app)
	})
}

func (s *Server) dependencyCandidates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.DepCandidates(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) createCrossDep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.CrossDepInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.Projects.CreateCrossDep(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

func (s *Server) deleteCrossDep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.Projects.DeleteCrossDep(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("id"))
	})
}

func (s *Server) planItemContracts(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.ContractOptions(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
		return map[string]any{"items": items}, err
	})
}

func (s *Server) projectTrace(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	off, err := s.ModulesOff(r.Context(), p.TenantID)
	if err != nil {
		s.EngineError(w, r, err)
		return
	}
	if off["demand"] {
		shared.WriteProblem(w, r, http.StatusNotFound, "module.disabled", "Demand")
		return
	}
	var update *projects.TraceLink
	if r.Method == "PUT" {
		update = &projects.TraceLink{}
		if !shared.DecodeJSON(w, r, update) {
			return
		}
	}
	shared.TenantJSON(s.State, w, r, p, update == nil, http.StatusOK, func(tx pgx.Tx) (*projects.ProjectTrace, error) {
		return s.Projects.ImpactLinks(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), update)
	})
}
