package report

import (
	"context"
	"net/http"
	"slices"
	"sort"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/api/profile"
	"regia/internal/api/shared"
	"regia/internal/engine"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
	"regia/internal/modules/projects"
	"regia/internal/modules/report"
	"regia/internal/modules/sectest"
	"regia/internal/platform/audit"
	"regia/internal/platform/auth"
	"regia/internal/platform/rbac"
)

// Indicatori configurabili e monitoraggio per eccezione. Il catalogo delle misure e il
// calcolo stanno in internal/modules/report (indicator*.go, measures*.go); qui si collegano le misure che dipendono
// da altri moduli (vulnerabilità, progetti), le rotte e il compositore dell'ordine del giorno degli organi di
// monitoraggio. Per aggiungere una misura da un altro modulo basta una chiamata a s.report.RegisterMeasure in
// indicatoriMisure.
func (s *Server) IndicatorsInit(mux *http.ServeMux) {
	if s.Engine == nil || s.Report == nil {
		return
	}
	s.indicatorMeasures()
	mux.HandleFunc("GET /api/v1/indicators", shared.InTenant(s.listIndicators))
	mux.HandleFunc("POST /api/v1/indicators", shared.InTenant(s.createIndicator))
	mux.HandleFunc("GET /api/v1/indicators/catalog", shared.InTenant(s.indicatorCatalog))
	mux.HandleFunc("GET /api/v1/indicators/summary", shared.InTenant(s.indicatorSummary))
	mux.HandleFunc("POST /api/v1/indicators/starter", shared.InTenant(s.addIndicatorStarter))
	mux.HandleFunc("GET /api/v1/indicators/quality-settings", shared.InTenant(s.getQualitySettings))
	mux.HandleFunc("PUT /api/v1/indicators/quality-settings", shared.InTenant(s.putQualitySettings))
	mux.HandleFunc("GET /api/v1/indicators/{id}", shared.InTenant(s.getIndicator))
	mux.HandleFunc("PATCH /api/v1/indicators/{id}", shared.InTenant(s.updateIndicator))
	mux.HandleFunc("DELETE /api/v1/indicators/{id}", shared.InTenant(s.deleteIndicator))
	mux.HandleFunc("POST /api/v1/indicators/{id}/compute", shared.InTenant(s.computeIndicator))
	mux.HandleFunc("GET /api/v1/monitoring", shared.InTenant(s.monitoring))
	if s.GovernanceService != nil && s.Projects != nil {
		s.GovernanceService.Compose(s.composeMonitoring)
	}
}

// systemActor è chi conta per gli indicatori: l'organizzazione intera, non ciò che vede una persona.
var systemActor = engine.Actor{Permissions: []string{"*"}}

// indicatorMeasures registra le misure che dipendono da altri moduli.
func (s *Server) indicatorMeasures() {
	s.Report.RegisterMeasure(report.Measure{
		Name: "open_vulnerabilities", Stock: true, Read: rbac.VulnRead,
		Params: []report.MeasureParam{{Key: "severity", Kind: report.ParamEnumList, Options: []string{"critical", "high", "medium", "low"}}},
		Run: func(ctx context.Context, tx pgx.Tx, env report.MeasureEnv, p map[string]any) (report.MeasureResult, error) {
			st, err := devsecops.OpenVulnerabilityStats(ctx, tx, report.PList(p, "severity"), env.Now)
			if err != nil {
				return report.MeasureResult{}, err
			}
			return report.MeasureResult{Count: float64(st.Count), Avg: st.AvgDays, Max: st.MaxDays}, nil
		},
	})
	s.Report.RegisterMeasure(report.Measure{
		Name: "projects_out_of_tolerance", Stock: true,
		Params: []report.MeasureParam{
			{Key: "areas", Kind: report.ParamEnumList, Options: []string{"schedule", "budget", "scope", "quality"}},
			{Key: "all", Kind: report.ParamBool},
		},
		Run: func(ctx context.Context, tx pgx.Tx, _ report.MeasureEnv, p map[string]any) (report.MeasureResult, error) {
			pf, err := s.Projects.Portfolio(ctx, tx, systemActor, false)
			if err != nil {
				return report.MeasureResult{}, err
			}
			if report.MeasureBool(p, "all") {
				return report.MeasureResult{Count: float64(len(pf.Projects))}, nil
			}
			only := map[string]bool{}
			for _, a := range report.PList(p, "areas") {
				only[a] = true
			}
			n := 0
			for _, pr := range pf.Projects {
				for _, a := range pr.Signals.OutOfTolerance() {
					if len(only) == 0 || only[a] {
						n++
						break
					}
				}
			}
			return report.MeasureResult{Count: float64(n)}, nil
		},
	})
	// Test di sicurezza periodici: le coppie applicazione e tipo di test scadute; con «richiedenti»
	// tutte quelle che hanno una ripetizione configurata, il denominatore; con «mai_fatti» anche quelle mai eseguite.
	s.Report.RegisterMeasure(report.Measure{
		Name: "overdue_security_tests", Stock: true, Read: rbac.VulnRead,
		Params: []report.MeasureParam{
			{Key: "kinds", Kind: report.ParamEnumList, Options: sectest.Kinds},
			{Key: "requiring", Kind: report.ParamBool},
			{Key: "never_done", Kind: report.ParamBool},
		},
		Run: func(ctx context.Context, tx pgx.Tx, _ report.MeasureEnv, p map[string]any) (report.MeasureResult, error) {
			if s.SecurityTests == nil {
				return report.MeasureResult{}, nil
			}
			c, err := s.SecurityTests.CountDue(ctx, tx, report.PList(p, "kinds"))
			if err != nil {
				return report.MeasureResult{}, err
			}
			switch {
			case report.MeasureBool(p, "requiring"):
				return report.MeasureResult{Count: float64(c.Required)}, nil
			case report.MeasureBool(p, "never_done"):
				return report.MeasureResult{Count: float64(c.Overdue + c.Never)}, nil
			}
			return report.MeasureResult{Count: float64(c.Overdue)}, nil
		},
	})
}

// listIndicators elenca gli indicatori che riguardano il lavoro della persona, con valore corrente, andamento e scomposizione.
// Con scope=all, per chi li configura, tutti: anche quelli spenti e quelli delle altre aree.
// La risposta dice se la persona può configurarli e quante voci del pacchetto di partenza mancano.
func (s *Server) listIndicators(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		items, err := s.Report.Indicators(r.Context(), tx, a)
		if err != nil {
			return nil, err
		}
		out := indicatorListResponse{Items: nonNil(items), CanConfigure: report.CanConfigureIndicators(a)}
		if out.CanConfigure {
			out.StarterMissing = starterMissing(items)
		}
		if !out.CanConfigure || r.URL.Query().Get("scope") != "all" {
			out.Items, err = s.indicatorsForPerson(r.Context(), tx, p, items)
		}
		return out, err
	})
}

// starterMissing conta le voci del pacchetto di partenza che l'organizzazione non ha.
func starterMissing(items []*report.IndicatorView) int {
	missing := 0
	for _, k := range report.StarterKeys() {
		if !slices.ContainsFunc(items, func(it *report.IndicatorView) bool { return it.Key == k }) {
			missing++
		}
	}
	return missing
}

// indicatorsForPerson tiene gli indicatori delle aree in cui la persona lavora.
func (s *Server) indicatorsForPerson(ctx context.Context, tx pgx.Tx, p *auth.Principal, all []*report.IndicatorView) ([]*report.IndicatorView, error) {
	areas, err := profile.WorkAreas(ctx, tx, p)
	if err != nil {
		return nil, err
	}
	return report.IndicatorsForPerson(all, areas), nil
}

func nonNil(l []*report.IndicatorView) []*report.IndicatorView {
	if l == nil {
		return []*report.IndicatorView{}
	}
	return l
}

// getIndicator restituisce un indicatore con valore corrente, andamento e scomposizione.
func (s *Server) getIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (*report.IndicatorView, error) {
		return s.Report.GetIndicator(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// createIndicator crea un indicatore.
// Serve il permesso di configurare gli indicatori.
func (s *Server) createIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.IndicatorInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusCreated, func(tx pgx.Tx) (*report.IndicatorView, error) {
		return s.Report.CreateIndicator(r.Context(), tx, shared.ActorOf(r, p), in)
	})
}

// updateIndicator modifica un indicatore.
// Serve il permesso di configurare gli indicatori.
func (s *Server) updateIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in report.IndicatorInput
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.IndicatorView, error) {
		return s.Report.UpdateIndicator(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"), in)
	})
}

// deleteIndicator elimina un indicatore.
// Serve il permesso di configurare gli indicatori.
func (s *Server) deleteIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusNoContent, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, s.Report.DeleteIndicator(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// computeIndicator ricalcola un indicatore a mano: il periodo corrente e, per i periodi di calendario, quello appena chiuso.
// Serve il permesso di configurare gli indicatori.
func (s *Server) computeIndicator(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (*report.IndicatorView, error) {
		return s.Report.Compute(r.Context(), tx, shared.ActorOf(r, p), r.PathValue("id"))
	})
}

// addIndicatorStarter aggiunge gli indicatori del pacchetto di partenza che mancano e li calcola.
// Restituisce le chiavi aggiunte e quante ne ha saltate perché già presenti.
func (s *Server) addIndicatorStarter(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		added, err := s.Report.AddStarter(r.Context(), tx, shared.ActorOf(r, p))
		if added == nil {
			added = []string{}
		}
		return starterResponse{Added: added, Skipped: len(report.StarterKeys()) - len(added)}, err
	})
}

// indicatorSummary: quanti indicatori della persona sono fuori soglia, per la riga del cruscotto, e se le schede
// Monitoraggio e Indicatori hanno qualcosa da mostrarle.
func (s *Server) indicatorSummary(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		var out indicatorSummaryResponse
		// Gli indicatori contano tutta l'organizzazione: chi legge solo alcune unità (il direttore nel suo
		// cruscotto) non ne riceve, e la riga del cruscotto non compare.
		actor := shared.ActorOf(r, p)
		if !actor.Has("element.read") {
			return out, nil
		}
		items, err := s.Report.Indicators(r.Context(), tx, actor)
		if err != nil {
			return nil, err
		}
		if items, err = s.indicatorsForPerson(r.Context(), tx, p, items); err != nil {
			return nil, err
		}
		for _, it := range items {
			st := "nodata"
			if it.Current != nil {
				st = it.Current.Status
			}
			out.count(st)
		}
		out.CanConfigure = report.CanConfigureIndicators(actor)
		found, err := s.Engine.Search(r.Context(), tx, actor, "tipo: project", 1, "")
		if err != nil {
			return nil, err
		}
		out.Projects = len(found.Items) > 0
		return out, nil
	})
}

// indicatorCatalog: le misure con i parametri dichiarati e ciò che l'editor deve proporre (tipi di valutazione, campi).
func (s *Server) indicatorCatalog(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		var ms []catalogMeasure
		for _, m := range s.Report.Measures() {
			params := m.Params
			if params == nil {
				params = []report.MeasureParam{}
			}
			ms = append(ms, catalogMeasure{Name: m.Name, Params: params, Breakdown: m.Breakdown, Stock: m.Stock})
		}
		reviewTypes, err := report.ReviewTypeChoices(r.Context(), tx)
		if err != nil {
			return nil, err
		}
		fields, err := report.FieldChoices(r.Context(), tx)
		if err != nil {
			return nil, err
		}
		sort.SliceStable(ms, func(i, j int) bool { return ms[i].Name < ms[j].Name })
		return indicatorCatalogResponse{Measures: ms, ReviewTypes: reviewTypes, Fields: fields,
			Aggregates: []string{"ratio", "count", "avg", "max"}, Units: []string{"percent", "count", "days"},
			Periods:    []string{"month", "quarter", "year", "rolling_30", "rolling_90", "now"},
			Directions: []string{"higher_better", "lower_better"}}, nil
	})
}

// getQualitySettings restituisce la soglia di blocchi di qualità degli indicatori.
// Serve il permesso di lettura degli elementi.
func (s *Server) getQualitySettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		n, err := projects.QualityThreshold(r.Context(), tx)
		return qualitySettingsResponse{QualityBlockersMax: n, CanConfigure: report.CanConfigureIndicators(a)}, err
	})
}

// putQualitySettings imposta la soglia di blocchi di qualità degli indicatori.
// Serve il permesso di configurare gli indicatori; la modifica è registrata nel registro delle attività.
func (s *Server) putQualitySettings(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	var in struct {
		Max int `json:"quality_blockers_max"`
	}
	if !shared.DecodeJSON(w, r, &in) {
		return
	}
	shared.TenantJSON(s.State, w, r, p, false, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		if err := projects.SetQualityThreshold(r.Context(), tx, a, in.Max); err != nil {
			return nil, err
		}
		err := audit.AppendPayload(r.Context(), tx, audit.Event{Action: "report.indicator.quality", EntityType: "project_settings",
			ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}, qualityAudit{QualityBlockersMax: in.Max})
		return qualitySettingsResponse{QualityBlockersMax: in.Max, CanConfigure: true}, err
	})
}

// monitoring: in alto gli indicatori fuori soglia; sotto i progetti fuori tolleranza con il motivo; infine speso e
// previsto dei progetti che hanno un budget visibile a chi legge.
func (s *Server) monitoring(w http.ResponseWriter, r *http.Request, p *auth.Principal) {
	shared.TenantJSON(s.State, w, r, p, true, http.StatusOK, func(tx pgx.Tx) (any, error) {
		a := shared.ActorOf(r, p)
		if !a.Has("element.read") {
			return nil, engine.ErrForbidden
		}
		all, err := s.Report.Indicators(r.Context(), tx, a)
		if err != nil {
			return nil, err
		}
		if all, err = s.indicatorsForPerson(r.Context(), tx, p, all); err != nil {
			return nil, err
		}
		out := []*report.IndicatorView{}
		for _, it := range all {
			if it.Current != nil && (it.Current.Status == "alert" || it.Current.Status == "warn") {
				out = append(out, it)
			}
		}
		sort.SliceStable(out, func(i, j int) bool { return out[i].Current.Status == "alert" && out[j].Current.Status != "alert" })
		pf, err := s.Projects.Portfolio(r.Context(), tx, a, false)
		if err != nil {
			return nil, err
		}
		pr, budgets := []monitoringProject{}, []projects.PortfolioProject{}
		for _, row := range pf.Projects {
			if o := row.Signals.OutOfTolerance(); len(o) > 0 {
				pr = append(pr, monitoringProject{PortfolioProject: row, Out: o})
			}
			if row.Budget != nil {
				budgets = append(budgets, row)
			}
		}
		sort.SliceStable(pr, func(i, j int) bool { return len(pr[i].Out) > len(pr[j].Out) })
		return monitoringResponse{Indicators: out, Projects: pr, Budgets: budgets, ProjectsTotal: len(pf.Projects)}, nil
	})
}

// composeMonitoring: gli organi di tipo «monitoring» (per esempio la riunione di avanzamento) ricevono alla
// convocazione i progetti fuori tolleranza come punti «per informazione». Un progetto già tra i punti ancora aperti
// di un'altra seduta dello stesso organo non si ripete; nella stessa seduta lo evita l'iscrizione.
func (s *Server) composeMonitoring(ctx context.Context, tx pgx.Tx, _ engine.Actor, c governance.ComposeContext) ([]governance.AgendaPoint, error) {
	if c.BodyKind != "monitoring" {
		return nil, nil
	}
	pf, err := s.Projects.Portfolio(ctx, tx, systemActor, false)
	if err != nil {
		return nil, err
	}
	var out []governance.AgendaPoint
	for _, row := range pf.Projects {
		if len(row.Signals.OutOfTolerance()) == 0 {
			continue
		}
		pending, err := governance.HasOtherPendingAgendaItem(ctx, tx, row.ID, c.BodyID, c.MeetingID)
		if err != nil {
			return nil, err
		}
		if !pending {
			out = append(out, governance.AgendaPoint{ElementID: row.ID, Purpose: governance.PurposeInfo})
		}
	}
	return out, nil
}
