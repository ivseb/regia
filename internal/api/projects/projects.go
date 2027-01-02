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
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/asks"
	"regia/internal/modules/projects"
	"regia/internal/modules/report"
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
	s.Projects.Budget = s.projectBudgets
	s.Projects.Epic = func(ctx context.Context, tx pgx.Tx, actor engine.Actor, wpRef string) (*engine.Element, error) {
		return s.Work.CreateEpicFor(ctx, tx, actor, wpRef)
	}
	// Passo 5: il budget approvato (o la previsione, o un trasferimento) ricontrolla le tolleranze del
	// progetto; lo status report del progetto parte dai suoi numeri.
	if s.Finance != nil {
		s.Finance.Changed = s.Projects.BudgetChanged
	}
	// Una variazione che chiede altri soldi si firma firmando la nuova versione del budget.
	if s.Asks != nil {
		s.Projects.Money = changeMoney{s.Asks}
		s.Asks.For(asks.OriginChange, changeAsks{s.Projects})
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

// projectBudgets dà ai progetti il loro budget (progetto e richieste confluite) dal modulo finance; chi non ha né
// budget né costi manca.
func (s *Server) projectBudgets(ctx context.Context, tx pgx.Tx, actor engine.Actor, requests map[string][]string) (map[string]*projects.Budget, error) {
	if s.Finance == nil {
		return nil, nil
	}
	totals, err := s.Finance.ProjectTotals(ctx, tx, actor, requests)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*projects.Budget, len(totals))
	for id, t := range totals {
		if len(t.Budgets) > 0 || t.ActualCents != 0 || t.CommittedCents != 0 {
			out[id] = projectBudget(t)
		}
	}
	return out, nil
}

func projectBudget(t *finance.Totals) *projects.Budget {
	out := &projects.Budget{Currency: t.Currency, EstimateLowCents: t.EstimateLowCents, EstimateHighCents: t.EstimateHighCents, ApprovedCents: t.ApprovedCents, ReturnedCents: t.ReturnedCents, PendingCents: t.PendingCents, SpentCents: t.ActualCents,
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
	return out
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
	// La parte del progetto: chi la segue, stima di costo, quota di budget e consumato (modules/projects/plan/part.go).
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
	s.projectOversightRoutes(mux)
	s.projectTrancheRoutes(mux) // budget a tranche (projects_tranche.go)
	s.projectMoneyRoutes(mux)   // soldi anno per anno e rate (projects_money.go)
	// La richiesta: il suo progetto (o se può diventarlo) e «Crea il progetto».
	mux.HandleFunc("GET /api/v1/demand/requests/{ref}/project", shared.InTenant(s.requestProject))
	mux.HandleFunc("POST /api/v1/demand/requests/{ref}/project", shared.InTenant(s.projectFromRequest))
}

// listProjects elenca i progetti leggibili da chi chiama, i più recenti prima o nell'ordine di sort (title, signal, progress, lead, dates, next, late; con «-» davanti, decrescente), a pagine (al massimo 200 per pagina). Per default solo gli aperti; si filtra con closed, q, program, attention (semaforo giallo o rosso) e held (parti ferme a un cancello).
func (s *Server) listProjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		limit, offset := shared.PageParams(r)
		if limit == 0 || limit > 200 {
			limit = 200
		}
		v := r.URL.Query()
		sort, desc := shared.SortParam(r)
		page, err := s.Projects.ListPage(r.Context(), tx, shared.ActorOf(r, p), projects.ListQuery{
			IncludeClosed: v.Get("closed") == "true", Text: v.Get("q"), Area: v.Get("program"), Sort: sort, Desc: desc,
			Attention: v.Get("attention") == "true", Held: v.Get("held") == "true", Limit: limit, Offset: offset})
		if err != nil {
			return nil, err
		}
		return projectPage{Items: page.Items, More: page.More, Total: page.Total}, nil
	})
}

// createProject crea un progetto da zero (obblighi, manutenzioni, progetti imposti dall'alto, home lab).
func (s *Server) createProject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.ProjectInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*engine.Element, error) {
		return s.Projects.CreateProject(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// projectSettings restituisce le impostazioni dei progetti dell'organizzazione, con i ruoli disponibili e se chi chiama può modificarle.
func (s *Server) projectSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Settings, error) {
		return s.Projects.SettingsFor(r.Context(), tx, shared.ActorOf(r, p))
	})
}

// saveProjectSettings salva le impostazioni dei progetti dell'organizzazione. Solo per chi amministra; i valori sono validati prima della scrittura.
func (s *Server) saveProjectSettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.SettingsInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Settings, error) {
		return s.Projects.SaveSettings(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// requestGate chiede l'approvazione del cancello di una fase del progetto nel motore delle approvazioni.
func (s *Server) requestGate(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Phase, error) {
		return s.Projects.RequestGate(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// attachRequest fa confluire un'altra richiesta approvata nel progetto.
func (s *Server) attachRequest(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in attachInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*engine.Element, error) {
		el, _, err := s.Projects.FromRequest(r.Context(), tx, shared.ActorOf(r, p), in.Request, r.PathValue("ref"))
		return el, err
	})
}

// requestProject restituisce i progetti della richiesta che chi chiama può leggere, il primo a parte, se la richiesta è approvata e se chi chiama può creare il primo progetto o aggiungerne un altro; un progetto annullato è segnalato come tale.
func (s *Server) requestProject(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.RequestProjects, error) {
		return s.Projects.ProjectsOfRequest(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
	})
}

// projectFromRequest fa della richiesta approvata il suo progetto; se la richiesta ne ha già uno lo restituisce senza crearne un altro.
// Il corpo è facoltativo e indica il PM e il referente di business: senza scelta il PM resta quello della richiesta o, se manca, diventa chi crea il progetto. Se il progetto c'era già, i ruoli non si toccano.
// Con additional_project_key (un UUID scelto da chi chiama) crea un altro progetto della stessa richiesta, con piano e conti propri e, se indicato, un titolo suo: ripetere la chiamata con la stessa chiave restituisce il progetto già creato.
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
		// Il PM scelto qui arriva dopo la nascita del progetto: le valutazioni già aperte passano a lui.
		if created && s.Reviews != nil {
			if err := s.Reviews.RolesChanged(r.Context(), tx, shared.ActorOf(r, p), el.ID); err != nil {
				return nil, err
			}
		}
		return createdOut{Project: el, Created: created}, nil
	})
}

// incomingWork restituisce il lavoro dei progetti pianificato sul team (o sullo spazio) indicato nelle prossime settimane.
func (s *Server) incomingWork(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	q := r.URL.Query()
	weeks, _ := strconv.Atoi(q.Get("weeks"))
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Incoming, error) {
		return s.Projects.IncomingWork(r.Context(), tx, shared.ActorOf(r, p), projects.IncomingInput{Team: q.Get("team"), Space: q.Get("space"), Weeks: weeks})
	})
}

// projectPortfolio restituisce il portafoglio dei progetti leggibili con i semafori per ambito; closed=true include anche i chiusi.
func (s *Server) projectPortfolio(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	closed := r.URL.Query().Get("closed") == "true"
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.Portfolio, error) {
		return s.Projects.Portfolio(r.Context(), tx, shared.ActorOf(r, p), closed)
	})
}

// applicationProjects elenca i work package dei progetti che toccano un'applicazione (query app) e i conflitti tra di essi.
func (s *Server) applicationProjects(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	app := r.URL.Query().Get("app")
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*projects.AppProjects, error) {
		return s.Projects.ApplicationProjects(r.Context(), tx, shared.ActorOf(r, p), app)
	})
}

// dependencyCandidates elenca le milestone aperte degli altri progetti che chi chiama legge e da cui il progetto può dipendere, prima quelle dello stesso programma.
func (s *Server) dependencyCandidates(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		items, err := s.Projects.DepCandidates(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"))
		return itemList(items), err
	})
}

// createCrossDep fa dipendere il progetto, o una sua voce, da una milestone di un altro progetto e restituisce il piano aggiornato. Serve poter pianificare il progetto e leggere la milestone.
func (s *Server) createCrossDep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in projects.CrossDepInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.Projects.CreateCrossDep(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), in)
	})
}

// deleteCrossDep toglie una dipendenza dalla milestone di un altro progetto e restituisce il piano aggiornato. Serve poter pianificare il progetto che dipende.
func (s *Server) deleteCrossDep(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*projects.Plan, error) {
		return s.Projects.DeleteCrossDep(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("ref"), r.PathValue("id"))
	})
}

// projectTrace legge (GET) o sostituisce (PUT) i collegamenti di impatto del progetto con altri elementi. Risponde 404 se il modulo demand è disattivato per l'organizzazione.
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
