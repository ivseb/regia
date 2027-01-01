package api

import (
	"crypto/rand"
	"net/http"
	"strings"

	accesshttp "regia/internal/api/access"
	adminhttp "regia/internal/api/admin"
	aihttp "regia/internal/api/ai"
	approvalshttp "regia/internal/api/approvals"
	architecturehttp "regia/internal/api/architecture"
	assignmentshttp "regia/internal/api/assignments"
	authhttp "regia/internal/api/auth"
	calendarhttp "regia/internal/api/calendar"
	changehttp "regia/internal/api/change"
	collabhttp "regia/internal/api/collab"
	configurationhttp "regia/internal/api/configuration"
	continuityhttp "regia/internal/api/continuity"
	deadlineshttp "regia/internal/api/deadlines"
	demandhttp "regia/internal/api/demand"
	devsecopshttp "regia/internal/api/devsecops"
	discoveryhttp "regia/internal/api/discovery"
	docplanhttp "regia/internal/api/docplan"
	elementshttp "regia/internal/api/elements"
	emergencyhttp "regia/internal/api/emergency"
	externalshttp "regia/internal/api/externals"
	financehttp "regia/internal/api/finance"
	governancehttp "regia/internal/api/governance"
	grchttp "regia/internal/api/grc"
	guidedhttp "regia/internal/api/guided"
	homehttp "regia/internal/api/home"
	importerhttp "regia/internal/api/importer"
	knowledgehttp "regia/internal/api/knowledge"
	oauthhttp "regia/internal/api/oauth"
	organizationhttp "regia/internal/api/organization"
	planninghttp "regia/internal/api/planning"
	platformhttp "regia/internal/api/platform"
	portfoliohttp "regia/internal/api/portfolio"
	privacyhttp "regia/internal/api/privacy"
	problemshttp "regia/internal/api/problems"
	processeshttp "regia/internal/api/processes"
	processmaphttp "regia/internal/api/processmap"
	profilehttp "regia/internal/api/profile"
	programshttp "regia/internal/api/programs"
	projectshttp "regia/internal/api/projects"
	reorghttp "regia/internal/api/reorg"
	reporthttp "regia/internal/api/report"
	requirementshttp "regia/internal/api/requirements"
	responsibilitieshttp "regia/internal/api/responsibilities"
	reviewshttp "regia/internal/api/reviews"
	riskhttp "regia/internal/api/risk"
	sandboxhttp "regia/internal/api/sandbox"
	scimhttp "regia/internal/api/scim"
	sectesthttp "regia/internal/api/sectest"
	sendbackhttp "regia/internal/api/sendback"
	setuphttp "regia/internal/api/setup"
	"regia/internal/api/shared"
	spahttp "regia/internal/api/spa"
	suppliershttp "regia/internal/api/suppliers"
	testmgmthttp "regia/internal/api/testmgmt"
	todohttp "regia/internal/api/todo"
	viewshttp "regia/internal/api/views"
	workhttp "regia/internal/api/work"
	"regia/internal/engine"
	"regia/internal/modules/change"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/externals"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/asks"
	"regia/internal/modules/governance"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/planning"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/privacy"
	"regia/internal/modules/problems"
	"regia/internal/modules/report"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
)

// New costruisce il server HTTP dalle opzioni: crea lo stato condiviso e i moduli che il server possiede (finanza, valutazioni, lavoro, pianificazione, …), usando quelli già passati in o.
func New(o shared.Options) *Server {
	shared.TrustedProxies = o.TrustedProxies
	cs := collabhttp.NewCollab(o)
	s := &Server{State: &shared.State{BackupDir: o.BackupDir, Setup: o.Setup, Collab: cs, DB: o.DB, Auth: o.Auth, Engine: o.Engine, Approvals: o.Approvals, FourEyes: engine.NewFourEyes(), Demand: o.Demand, Architecture: o.Arch, Planning: planning.New(o.Engine), Events: shared.NewHub(), Log: o.Log, Web: o.Web, Version: o.Version, Commit: o.Commit, Source: o.SourceURL, Dev: o.Dev, SessionTTL: o.SessionTTL}}
	s.OIDC, s.StateKey = o.OIDC, o.StateKey
	// Budget e costi: l'esito delle approvazioni di budget e trasferimenti lo applica il modulo.
	if o.Approvals != nil {
		s.Finance = finance.Register(o.Engine, o.Approvals)
		s.Asks = asks.Register(o.Engine, o.Approvals, s.Finance)
		o.Approvals.OnClose("value_review", portfoliohttp.CloseValue)
		o.Approvals.SeparateRequester("value_review")
	} else {
		s.Finance = finance.New(o.Engine, nil)
	}
	// Valutazioni con questionari: fatti e azioni delle regole sul motore.
	s.Reviews = o.Reviews
	if s.Reviews == nil && o.Engine != nil {
		s.Reviews = reviews.Register(o.Engine)
	}
	// Work management: fatti, azioni create_epic e degli sprint.
	s.Work = o.Work
	if s.Work == nil && o.Engine != nil {
		s.Work = work.Register(o.Engine)
	}
	// Avanzamento: campi di query del cruscotto sul motore.
	s.Report = o.Report
	if s.Report == nil && o.Engine != nil {
		s.Report = report.Register(o.Engine)
	}
	// Requisiti e deroghe: fatti, gate di rilascio, azioni delle regole,
	// requisiti dalle prescrizioni e approvazione delle deroghe.
	s.Requirements = o.Requirements
	if s.Requirements == nil && o.Engine != nil {
		s.Requirements = requirements.Register(o.Engine, o.Approvals)
	}
	// DevSecOps: fatti sull'applicazione e sulla richiesta, evidenze per i requisiti.
	s.DevSecOps = o.Devsecops
	if s.DevSecOps == nil && o.Engine != nil {
		s.DevSecOps = devsecops.Register(o.Engine, s.Requirements)
	}
	// Progetti: dopo il lavoro (create_epic) e la finanza (budget).
	(&projectshttp.Server{State: s.State}).ProjectsInit()
	// Timesheet: la settimana inviata passa dal motore delle approvazioni.
	if s.Work != nil {
		s.Work.UseApprovals(o.Approvals)
	}
	// Vulnerabilità governate: le eccezioni passano dal motore delle approvazioni.
	if s.DevSecOps != nil {
		s.DevSecOps.UseApprovals(o.Approvals)
	}
	if len(s.StateKey) == 0 {
		s.StateKey = make([]byte, 32)
		_, _ = rand.Read(s.StateKey)
	}
	// Persone e accessi, MFA e webhook (admin.go).
	(&adminhttp.Server{State: s.State}).AdminInit(o)
	(&collabhttp.Server{State: s.State}).PushInit(o)
	// Knowledge: documento controllato, campo di query "revisione".
	s.Knowledge = o.Knowledge
	if s.Knowledge == nil && o.Engine != nil {
		s.Knowledge = knowledge.Register(o.Engine, o.Approvals)
	}
	// Piano documentale dei progetti: serve Knowledge e i progetti (docplan.go).
	(&docplanhttp.Server{State: s.State}).PlandocInit()
	// DevSecOps: connettore GitHub e profili di pipeline (devsecops_github.go).
	(&devsecopshttp.Server{State: s.State}).GithubInit(o)
	// DevSecOps: connettore GitLab (devsecops_gitlab.go).
	(&devsecopshttp.Server{State: s.State}).GitlabInit(o)
	// DevSecOps: connettore Gitea (devsecops_gitea.go).
	(&devsecopshttp.Server{State: s.State}).GiteaInit(o)
	// DevSecOps: connettore ServiceNow in sola lettura (devsecops_servicenow.go).
	(&devsecopshttp.Server{State: s.State}).ServicenowInit(o)
	// DevSecOps: connettore ALM/Quality Center in sola lettura (devsecops_alm.go).
	(&devsecopshttp.Server{State: s.State}).AlmInit(o)
	// DevSecOps: connettore SonarQube in sola lettura (devsecops_sonar.go).
	(&devsecopshttp.Server{State: s.State}).SonarInit(o)
	// Rischi, fornitori ICT e incidenti: fatti, azioni e accettazione.
	s.Risk = o.Risk
	if s.Risk == nil && o.Engine != nil {
		s.Risk = risk.Register(o.Engine, o.Approvals)
	}
	// Conformità (grc.go).
	(&grchttp.Server{State: s.State}).GrcInit(o)
	// DevSecOps, gate di rilascio (devsecops_gate.go): conformità per le evidenze, approvazioni per gli override.
	(&devsecopshttp.Server{State: s.State}).GateInit(o)
	// Import di progetti da altri strumenti (imports.go).
	s.Importer = importerhttp.NewImporter(o, &importerhttp.Server{State: s.State})
	// Dal problema all'azione (problems.go).
	s.Problems = problems.New(o.Engine)
	s.Externals = externals.New(nil)
	// Continuità operativa (continuity.go): dopo la conformità, per le evidenze dei test.
	(&continuityhttp.Server{State: s.State}).ContinuityInit(o)
	// Gestione dei test (testing.go).
	(&testmgmthttp.Server{State: s.State}).TestingInit(o)
	// Change di esercizio come elemento con processo (change.go): dopo il DevSecOps, di cui ascolta gli eventi.
	if o.Engine != nil {
		s.Change = change.Register(o.Engine, o.Approvals)
	}
	// Test di sicurezza pianificati (sectest.go): dopo i requisiti e il DevSecOps.
	(&sectesthttp.Server{State: s.State}).SectestInit(o)
	// Revisione degli accessi (access.go): dopo la conformità, per le evidenze delle campagne.
	(&accesshttp.Server{State: s.State}).AccessInit(o)
	// Vista DPO: trattamenti, DPIA, violazioni e flussi di dati.
	s.Privacy = privacy.New()
	// AI: dopo i moduli, perché gli strumenti li usano.
	(&aihttp.Server{State: s.State}).AiInit(o)
	s.OCR = o.OCR
	s.LocalBriefTenants = o.LocalBriefTenants
	return s
}

// Handler restituisce il gestore di tutto il sito: rotte delle aree, governo e SCIM. Le rotte SCIM (prefisso scimhttp.ScimPrefix) hanno il loro token e non passano da sessione e permessi; il resto passa da sessione, perimetro e moduli attivi.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	s.registerAreaRoutes(mux)
	s.registerGovernanceRoutes(mux)
	s.registerRemainingRoutes(mux)

	app := s.Base(mux, shared.WithReason(profilehttp.WithBrowserLang(s.WithPrincipal(s.WithPerimeter(s.WithModules(s.Notify(mux)))))))
	// SCIM (scim.go): token dell'organizzazione, niente sessione né withPrincipal.
	scimMux := (&scimhttp.Server{State: s.State}).ScimHandler()
	scim := s.Base(scimMux, scimMux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == scimhttp.ScimPrefix || strings.HasPrefix(r.URL.Path, scimhttp.ScimPrefix+"/") {
			scim.ServeHTTP(w, r)
			return
		}
		app.ServeHTTP(w, r)
	})
}

// registerAreaRoutes registra le rotte di salute e quelle delle aree funzionali, più il flusso degli eventi.
func (s *Server) registerAreaRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", alive)
	mux.HandleFunc("GET /readyz", s.ready)
	mux.HandleFunc("GET /api/v1/health", s.health)

	authhttp.Register(mux, s.State)
	todohttp.Register(mux, s.State)
	configurationhttp.Register(mux, s.State)
	profilehttp.Register(mux, s.State)
	problemshttp.Register(mux, s.State)
	externalshttp.Register(mux, s.State)
	continuityhttp.Register(mux, s.State)
	testmgmthttp.Register(mux, s.State)
	changehttp.Register(mux, s.State)
	sectesthttp.Register(mux, s.State)
	accesshttp.Register(mux, s.State)
	emergencyhttp.Register(mux, s.State)
	setuphttp.Register(mux, s.State)
	processmaphttp.Register(mux, s.State)
	demandhttp.Register(mux, s.State)
	sandboxhttp.Register(mux, s.State)
	sendbackhttp.Register(mux, s.State)
	processeshttp.Register(mux, s.State)
	projectshttp.Register(mux, s.State)
	docplanhttp.Register(mux, s.State)
	reporthttp.Register(mux, s.State)
	aihttp.Register(mux, s.State)
	guidedhttp.Register(mux, s.State)
	discoveryhttp.Register(mux, s.State)
	oauthhttp.Register(mux, s.State)
	knowledgehttp.Register(mux, s.State)
	approvalshttp.Register(mux, s.State)
	responsibilitieshttp.Register(mux, s.State)
	calendarhttp.Register(mux, s.State)
	elementshttp.Register(mux, s.State)
	governancehttp.Register(mux, s.State)
	architecturehttp.Register(mux, s.State)
	grchttp.Register(mux, s.State)
	planninghttp.Register(mux, s.State)
	collabhttp.Register(mux, s.State)
	privacyhttp.Register(mux, s.State)
	mux.HandleFunc("GET /api/v1/events", shared.InTenant(s.StreamEvents))
}

// registerGovernanceRoutes crea i servizi di portafoglio e governo e registra le rotte che ne dipendono.
func (s *Server) registerGovernanceRoutes(mux *http.ServeMux) {
	s.Portfolio = portfolio.New(s.Engine)
	s.GovernanceService = governance.New(s.Engine, s.Approvals)
	s.GovernanceService.SetBudgets(governancehttp.GovBudgets{Finance: s.Finance})
	(&governancehttp.Server{State: s.State}).CabInit(mux)
	(&demandhttp.Server{State: s.State}).CampagnaInit(mux) // campagna di demand per esercizio
	(&reporthttp.Server{State: s.State}).IndicatorsInit(mux)
	(&governancehttp.Server{State: s.State}).AgendaInit(mux) // agenda prenotabile degli organi
	portfoliohttp.Register(mux, s.State)
	governancehttp.RegisterSessions(mux, s.State)

	governancehttp.RegisterMeetings(mux, s.State)
}

// registerRemainingRoutes registra le rotte delle altre aree, la risposta per i percorsi API inesistenti e l'interfaccia web.
func (s *Server) registerRemainingRoutes(mux *http.ServeMux) {
	financehttp.Register(mux, s.State)
	assignmentshttp.Register(mux, s.State)
	reorghttp.Register(mux, s.State)
	reviewshttp.Register(mux, s.State)
	elementshttp.RegisterFields(mux, s.State)
	reporthttp.RegisterReports(mux, s.State)
	requirementshttp.Register(mux, s.State)
	deadlineshttp.Register(mux, s.State)
	workhttp.Register(mux, s.State)
	programshttp.Register(mux, s.State)
	architecturehttp.RegisterDetails(mux, s.State)
	todohttp.RegisterDetails(mux, s.State)
	organizationhttp.Register(mux, s.State)
	adminhttp.Register(mux, s.State)
	platformhttp.Register(mux, s.State)
	viewshttp.Register(mux, s.State)
	homehttp.Register(mux, s.State)
	devsecopshttp.Register(mux, s.State)
	suppliershttp.Register(mux, s.State)
	knowledgehttp.RegisterDetails(mux, s.State)
	riskhttp.Register(mux, s.State)
	grchttp.RegisterControls(mux, s.State)
	importerhttp.Register(mux, s.State)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		shared.WriteProblem(w, r, http.StatusNotFound, "route.not_found", "percorso API inesistente")
	})
	mux.Handle("/", (&spahttp.Server{State: s.State}).Spa())
}

// alive segnala che il processo risponde, anche durante l’avvio del database.
func alive(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

// ready verifica che il database sia raggiungibile prima di ricevere traffico.
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	if err := s.DB.Ping(r.Context()); err != nil {
		shared.WriteProblem(w, r, http.StatusServiceUnavailable, "db.unavailable", "database non raggiungibile")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ready\n"))
}

type healthResponse struct {
	Commit  string `json:"commit"`
	Source  string `json:"source"`
	Status  string `json:"status"`
	Version string `json:"version"`
}

// health indica versione e provenienza del server attivo.
func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	shared.WriteJSON(w, http.StatusOK, healthResponse{Status: "ok", Version: s.Version, Commit: s.Commit, Source: shared.SourceLink(s.Source, s.Commit)})
}
