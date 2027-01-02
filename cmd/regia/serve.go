package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/engine/webhooks"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	almconn "regia/internal/modules/devsecops/connectors/alm"
	gtconn "regia/internal/modules/devsecops/connectors/gitea"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	glconn "regia/internal/modules/devsecops/connectors/gitlab"
	snconn "regia/internal/modules/devsecops/connectors/servicenow"
	sonarconn "regia/internal/modules/devsecops/connectors/sonar"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/emergency"
	"regia/internal/modules/finance"
	"regia/internal/modules/grc"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/reorg"
	"regia/internal/modules/report"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/testmgmt"
	"regia/internal/platform/auth"
	"regia/internal/platform/config"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/telemetry"
	"regia/internal/platform/webpush"
	"regia/internal/webui"
)

func cmdServe(ctx context.Context, args []string) error {
	cfg, err := config.Load(flag.NewFlagSet("serve", flag.ContinueOnError), args)
	if err != nil {
		return err
	}
	log := configuredLogger(cfg, telemetry.LogAttribute)
	// Limite morbido per il garbage collector: tiene il processo nel budget di memoria
	// (architecture.md §7) restituendo prima la memoria al sistema. GOMEMLIMIT lo sovrascrive.
	// 30 MiB: con 40 il picco sotto carico (8 client, 300.000 elementi) era di 56-59 MB di RSS,
	// con 30 di 46-49 MB; il costo è qualche GC in più (docs/benchmark.md, «Il budget»).
	if cfg.MemoryLimit == "" {
		debug.SetMemoryLimit(30 << 20)
	}
	go releaseMemory(ctx)
	startPprof(cfg.Pprof, log)
	ctx, observer, err := telemetry.Open(ctx, cfg.MetricsAddr, cfg.TraceEndpoint())
	if err != nil {
		return err
	}
	rt, err := start(ctx, cfg, log)
	if err != nil {
		observer.Close()
		return err
	}
	defer rt.close()
	defer observer.Close()
	observer.Serve(rt.db.App, rt.db.Owner, log)

	st := &serveState{cfg: cfg, log: log, rt: rt}
	st.authSvc = auth.NewService(rt.db, cfg.SessionTTL)
	if st.oidcClient, st.stateKey, err = loadOIDC(cfg, st.authSvc, log); err != nil {
		return err
	}
	st.eng = engine.New()
	st.mods = registerModules(st.eng)
	if st.box, err = loadSecretBox(cfg, st.authSvc); err != nil {
		return err
	}
	st.jobs = workers{ctx: ctx, db: rt.db, log: log, enabled: cfg.Workers.Enabled}
	st.startWebhooks()
	if st.conns, err = st.startConnectors(); err != nil {
		return err
	}
	st.inviteMail = inviteMailSender(cfg)
	if st.push, err = browserPush(cfg, st.box); err != nil {
		return err
	}
	apiSrv, err := st.newAPI(ctx)
	if err != nil {
		return err
	}
	st.startPeriodicJobs(apiSrv)
	srv := newHTTPServer(ctx, cfg, apiSrv)
	st.startRemainingJobs()
	return serveUntilDone(ctx, srv, cfg, log)
}

// serveState raccoglie ciò che i passi di avvio del server si passano l'un l'altro.
type serveState struct {
	cfg        config.Config
	log        *slog.Logger
	rt         *runtime
	authSvc    *auth.Service
	oidcClient *auth.OIDC
	stateKey   []byte
	eng        *engine.Service
	mods       moduleSet
	box        *secretbox.Box
	jobs       workers
	hooks      *webhooks.Service
	conns      connectorSet
	inviteMail notify.Sender
	push       *webpush.Client
}

// moduleSet sono i servizi dei moduli registrati sul motore.
type moduleSet struct {
	approvals *approval.Service
	demand    *demand.Service
	arch      *architecture.Service
	reviews   *reviews.Service
	report    *report.Service
	req       *requirements.Service
	dso       *devsecops.Service
	kb        *knowledge.Service
	risk      *risk.Service
	grc       *grc.Service
}

// connectorSet sono i connettori DevSecOps in-process.
type connectorSet struct {
	gh    *ghconn.Service
	gl    *glconn.Service
	gt    *gtconn.Service
	sn    *snconn.Service
	alm   *almconn.Service
	sonar *sonarconn.Service
}

// loadOIDC prepara il client OIDC e la chiave che firma il cookie del flusso, se l'accesso unico è attivo.
func loadOIDC(cfg config.Config, authSvc *auth.Service, log *slog.Logger) (*auth.OIDC, []byte, error) {
	if !cfg.OIDC.Enabled() {
		return nil, nil, nil
	}
	oidcClient := auth.NewOIDC(cfg.OIDC, nil)
	authSvc.DisablePasswordLogin(cfg.OIDC.Only)
	stateKey, err := loadKey(filepath.Join(cfg.DataDir, "keys", "oidc-state.key"))
	if err != nil {
		return oidcClient, nil, err
	}
	log.Info("accesso unico OIDC attivo", "issuer", cfg.OIDC.Issuer, "solo_sso", cfg.OIDC.Only)
	return oidcClient, stateKey, nil
}

// registerModules registra i moduli sul motore, nell'ordine in cui dipendono l'uno dall'altro.
func registerModules(eng *engine.Service) moduleSet {
	var m moduleSet
	m.approvals = approval.Register(eng)
	m.demand = demand.Register(eng, m.approvals)
	m.arch = architecture.Register(eng)
	// Valutazioni: fatti, azioni delle regole e job degli SLA.
	m.reviews = reviews.Register(eng)
	// Avanzamento: campi di query del cruscotto e promemoria dei report.
	m.report = report.Register(eng)
	// Requisiti e deroghe: fatti, gate di rilascio, azioni e scadenze.
	m.req = requirements.Register(eng, m.approvals)
	// DevSecOps: implementa l'Ingestor del contratto neutro (API di push e
	// connettori), fatti sull'applicazione e sulla richiesta, evidenze per i requisiti.
	m.dso = devsecops.Register(eng, m.req)
	// Knowledge: documento controllato, revisioni periodiche dei documenti.
	m.kb = knowledge.Register(eng, m.approvals)
	// Rischi, fornitori ICT e incidenti: fatti, azioni, accettazione e scadenze.
	m.risk = risk.Register(eng, m.approvals)
	// Conformità: fatti del controllo e ricalcolo orario dell'applicabilità.
	m.grc = grc.Register(eng)
	return m
}

// loadSecretBox carica la chiave applicativa e la collega al servizio di accesso.
func loadSecretBox(cfg config.Config, authSvc *auth.Service) (*secretbox.Box, error) {
	// Chiave applicativa (<data>/keys/secrets.key): cifra i segreti MFA e dei webhook.
	// Va nel backup insieme al database: senza, quei segreti non si decifrano più.
	key, err := secretbox.LoadKey(filepath.Join(cfg.DataDir, "keys", "secrets.key"))
	if err != nil {
		return nil, err
	}
	box, err := secretbox.New(key)
	if err != nil {
		return nil, err
	}
	authSvc.SetSecretBox(box)
	return box, nil
}

// startWebhooks avvia il worker delle consegne in uscita, con protezione SSRF.
func (st *serveState) startWebhooks() {
	cfg := st.cfg
	allowPrivate := cfg.Dev || cfg.Connectors.WebhookAllowPrivate
	st.hooks = webhooks.New(webhooks.Options{DB: st.rt.db, Eng: st.eng, Box: st.box, AllowPrivate: allowPrivate, BaseURL: cfg.Collab.BaseURL, Log: st.log})
	st.jobs.start(cfg.Workers.Webhook, st.hooks.Run)
	if allowPrivate && !cfg.Dev {
		st.log.Warn("webhook verso indirizzi interni consentiti (REGIA_WEBHOOK_ALLOW_PRIVATE): protezione SSRF disattivata")
	}
}

// startConnectors crea e avvia i connettori DevSecOps; si ferma al primo che non si configura.
func (st *serveState) startConnectors() (connectorSet, error) {
	var c connectorSet
	var err error
	d, box, cfg, log, intervals := st.rt.db, st.box, st.cfg, st.log, st.cfg.Workers
	// DevSecOps, connettore GitHub (fase 1): sincronizzazione periodica in-process. Gli
	// oggetti del contratto vanno all'Ingestor del modulo devsecops; finché non c'è (nil) il
	// connettore gira lo stesso ma non salva i dati letti.
	var dsoIngestor contract.Ingestor = st.mods.dso
	c.gh = devsecopsGitHub(d, box, cfg, dsoIngestor, log)
	st.jobs.start(intervals.GitHub, c.gh.Run)
	// DevSecOps, connettore GitLab (fase 5b): stesso schema, stesso Ingestor.
	c.gl = devsecopsGitLab(d, box, cfg, dsoIngestor, log)
	st.jobs.start(intervals.GitLab, c.gl.Run)
	// DevSecOps, connettore Gitea: stesso schema, stesso Ingestor.
	c.gt = devsecopsGitea(d, box, cfg, dsoIngestor, log)
	st.jobs.start(intervals.Gitea, c.gt.Run)
	// DevSecOps, connettore ServiceNow in sola lettura: incidenti e change dei servizi CMDB associati.
	if c.sn, err = devsecopsServiceNow(d, box, cfg, st.mods.dso, log); err != nil {
		return c, err
	}
	st.jobs.start(intervals.ServiceNow, c.sn.Run)
	// DevSecOps, connettore ALM/Quality Center in sola lettura: test set, esecuzioni e difetti.
	if c.alm, err = devsecopsALM(d, box, cfg, log); err != nil {
		return c, err
	}
	st.jobs.start(intervals.ALM, c.alm.Run)
	// DevSecOps, connettore SonarQube in sola lettura: quality gate e metriche dei progetti associati.
	if c.sonar, err = devsecopsSonar(d, box, cfg, log); err != nil {
		return c, err
	}
	st.jobs.start(intervals.Sonar, c.sonar.Run)
	// Elenchi pubblici dei problemi usati in attacchi: escono in rete solo se un'organizzazione li usa.
	lists, err := devsecopsExploited(d, cfg, log)
	if err != nil {
		return c, err
	}
	st.jobs.start(intervals.PublicLists, lists.Run)
	return c, nil
}

// inviteMailSender dà il mittente SMTP per inviti e link della password; nil se SMTP non è configurato.
func inviteMailSender(cfg config.Config) notify.Sender {
	// Inviti e link della password per email: solo con SMTP (altrimenti link da copiare).
	if mc := (notify.SMTPConfig{Host: cfg.Collab.SMTPHost, Port: cfg.Collab.SMTPPort, User: cfg.Collab.SMTPUser,
		Password: cfg.Collab.SMTPPassword, From: cfg.Collab.SMTPFrom}); mc.Enabled() {
		return notify.SMTPSender{Cfg: mc}
	}
	return nil
}

// newAPI prepara OCR e primo avvio e costruisce il server API con tutti i servizi.
func (st *serveState) newAPI(ctx context.Context) (*api.Server, error) {
	cfg, log, mods, conns := st.cfg, st.log, st.mods, st.conns
	ocr, err := api.NewOCR(cfg.OCRURL, cfg.OCRTenant, cfg.OCRDir)
	if err != nil {
		log.Warn("OCR non disponibile, lettura locale invariata", "err", err)
	}
	setup, err := api.PrepareInitialSetup(ctx, st.rt.db, cfg.DataDir)
	if err != nil {
		return nil, err
	}
	if setup != nil {
		log.Info("istanza vuota: codice di primo avvio in keys/setup.code, valido 60 minuti")
	}
	var dsoIngestor contract.Ingestor = mods.dso
	return api.New(api.Options{BackupDir: cfg.Backup.Dir,
		Setup:             setup,
		LocalBriefTenants: cfg.LocalBriefTenants,
		OCR:               ocr,
		DB:                st.rt.db, Auth: st.authSvc, Engine: st.eng, Approvals: mods.approvals, Demand: mods.demand, Arch: mods.arch, Log: log, Web: webui.FS(),
		Version: version, Commit: commit, SourceURL: cfg.SourceURL, Dev: cfg.Dev, SessionTTL: cfg.SessionTTL, TrustedProxies: cfg.TrustedProxies,
		FilesDir: filepath.Join(cfg.DataDir, "files"), MaxUploadBytes: int64(cfg.Collab.MaxUploadMB) << 20,
		OIDC: st.oidcClient, StateKey: st.stateKey,
		Reviews: mods.reviews, Requirements: mods.req,
		Report:    mods.report,
		Devsecops: mods.dso,
		SecretBox: st.box, Webhooks: st.hooks, InviteMail: st.inviteMail, BaseURL: cfg.Collab.BaseURL, Push: st.push,
		Knowledge: mods.kb,
		GitHub:    conns.gh, DevSecOpsIngestor: dsoIngestor, ConnectorAllowPrivate: cfg.Connectors.AllowPrivate,
		GitLab:             conns.gl,
		Gitea:              conns.gt,
		ServiceNow:         conns.sn,
		ALM:                conns.alm,
		SkipImportRecovery: !cfg.Workers.Enabled,
		Sonar:              conns.sonar,
		Risk:               mods.risk,
		GRC:                mods.grc,
		// Import di progetti: connettori verso Jira o YouTrack nella rete interna solo se consentito.
		ImportAllowPrivate: cfg.Connectors.ImportAllowPrivate,
	}), nil
}

// startPeriodicJobs avvia i cicli periodici dei moduli e del motore.
func (st *serveState) startPeriodicJobs(apiSrv *api.Server) {
	jobs, intervals, mods, eng := st.jobs, st.cfg.Workers, st.mods, st.eng
	// AI: conservazione delle conversazioni (retention_days del tenant, 90 di default).
	jobs.withLog(intervals.AIRetention, apiSrv.AI().Run)
	// Wiki personali: aggiornamento con l'AI per chi l'ha acceso o l'ha chiesto.
	jobs.withLog(intervals.Wiki, apiSrv.AI().RunWiki)
	// Discovery: lettura del materiale in coda e di quello nuovo, per chi l'ha accesa.
	jobs.withLog(intervals.Discovery, apiSrv.RunDiscoveryReadings)
	jobs.withDB(intervals.GRC, mods.grc.RunRecompute)
	// Metriche DORA: ricalcolo orario dei punti di metric_points (DevSecOps, fase 5a).
	jobs.withDB(intervals.DORA, mods.dso.RunDora)
	// Test di sicurezza: scadenze secondo la criticità, avviso una volta sola (sectest/cadence.go).
	jobs.withDB(intervals.SecurityCadence, apiSrv.Sectest().RunCadence)
	jobs.withDB(intervals.ReviewSLA, mods.reviews.RunSLA)
	// Approvazioni ferme oltre la scadenza dell'iter: escalation una volta sola (approval/reminders.go).
	jobs.withDB(intervals.Approval, mods.approvals.RunDeadlines)
	// Cancelli di fase senza firma già pronti: la regola può cambiare a progetti in corso.
	jobs.withDB(intervals.Approval, apiSrv.Projects.RunAutomaticGates)
	jobs.withDB(intervals.TestingCondition, testmgmt.RunConditionReminders)
	jobs.withDB(intervals.Report, mods.report.RunReminders)
	// Campagna di demand: solleciti 7 e 1 giorno prima delle scadenze per gruppo.
	jobs.withDB(intervals.DemandCampaign, apiSrv.Campaigns().RunReminders)
	// Indicatori: calcolo giornaliero del periodo corrente e chiusura del precedente.
	jobs.withDB(intervals.Indicators, mods.report.RunIndicators)
	// Versioni dei processi programmate: alla data di entrata in vigore la precedente diventa deprecata e
	// le richieste previste dalla regola di transizione migrano.
	jobs.withDB(intervals.Process, eng.RunVersions)
	// Limiti di permanenza nelle fasi: avviso una volta per permanenza.
	jobs.withDB(intervals.ReviewSLA, eng.RunPhaseLimits)
	jobs.withDB(intervals.Requirement, mods.req.RunExpiry)
	jobs.withDB(intervals.Knowledge, mods.kb.RunReminders)
	// Revisione degli accessi: scadenze, promemoria delle campagne, segnalazioni all'IdP verificate.
	jobs.withLog(intervals.Access, apiSrv.Access().Run)
	// Riorganizzazioni programmate: si applicano nel giorno di efficacia.
	jobs.withDB(intervals.Reorg, reorg.RunDue)
	jobs.withDB(intervals.Emergency, emergency.RunEnded)
	jobs.withDB(intervals.Risk, mods.risk.RunDeadlines)
	// Esiti promessi dagli organi (agenda prenotabile): sollecito il giorno prima e il giorno dopo.
	jobs.withDB(intervals.Booking, apiSrv.Governance().RunBookingReminders)
	// Automazioni: regole dei processi a tempo e periodiche (docs/development/automations.md).
	jobs.withDB(intervals.Automation, eng.RunAutomations)
	// Vulnerabilità governate: scadenze, eccezioni scadute ed escalation.
	jobs.withDB(intervals.Vulnerability, mods.dso.RunVulnerabilities)
	// Il report della sicurezza per chi lo vuole ogni mese.
	jobs.withDB(intervals.Vulnerability, mods.dso.RunMonthlyReports)
	jobs.start(st.cfg.Collab.PushInterval, notify.NewPusher(st.rt.db, st.push, st.cfg.Collab.PushInterval, st.log).Run)
	// Anche una replica solo HTTP accoda le notifiche per la replica che invia.
	if st.inviteMail != nil {
		cfg, log, rt, inviteMail := st.cfg, st.log, st.rt, st.inviteMail
		notify.EnableEmail(true)
		jobs.start(cfg.Collab.MailInterval, func(ctx context.Context, interval time.Duration) {
			log.Info("email delle notifiche attive", "smtp", cfg.Collab.SMTPHost, "interval", interval.String())
			notify.NewMailer(rt.db, inviteMail, interval, cfg.Collab.BaseURL, log).Run(ctx)
		})
	}
}

// newHTTPServer costruisce il server HTTP e registra gli arresti ordinati dei flussi aperti.
func newHTTPServer(ctx context.Context, cfg config.Config, apiSrv *api.Server) *http.Server {
	srv := &http.Server{
		// L'arresto ordinato lascia terminare le richieste già accettate.
		BaseContext:       func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
		Addr:              cfg.HTTPAddr,
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
	}
	// I flussi di eventi restano aperti: allo spegnimento si chiudono per primi.
	srv.RegisterOnShutdown(apiSrv.Close)
	// Gli import in background si fermano a fine lotto e restano da riprendere.
	srv.RegisterOnShutdown(apiSrv.CloseImports)
	return srv
}

// startRemainingJobs avvia l'earned value e la pulizia delle sessioni, dopo la creazione del server HTTP.
func (st *serveState) startRemainingJobs() {
	jobs, intervals, log, authSvc := st.jobs, st.cfg.Workers, st.log, st.authSvc
	// Earned value: fotografia giornaliera dei progetti che lo usano.
	jobs.withDB(intervals.EarnedValue, finance.RunDaily)

	jobs.start(intervals.SessionCleanup, func(ctx context.Context, interval time.Duration) {
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if n, err := telemetry.Run(ctx, "session_cleanup", authSvc.PurgeExpired); err != nil {
					log.Warn("pulizia sessioni", "error", err)
				} else if n > 0 {
					log.Info("sessioni scadute rimosse", "count", n)
				}
			}
		}
	})
}

// serveUntilDone fa partire il server e attende l'errore di ascolto o il segnale di arresto, poi chiude con ordine.
func serveUntilDone(ctx context.Context, srv *http.Server, cfg config.Config, log *slog.Logger) error {
	errCh := make(chan error, 1)
	go func() {
		log.Info("server avviato", "addr", cfg.HTTPAddr, "version", version, "dev", cfg.Dev)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("arresto in corso: chiudo le richieste aperte")
		sctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := srv.Shutdown(sctx); err != nil {
			log.Warn("arresto del server HTTP", "error", err)
		}
	}
	return nil
}

// loadKey legge una chiave di 32 byte dalla cartella dati, creandola al primo avvio
// (permessi 0600). Firma il cookie del flusso OIDC: resta valida tra i riavvii.
func loadKey(path string) ([]byte, error) {
	if b, err := os.ReadFile(path); err == nil && len(b) == 32 {
		return b, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, os.WriteFile(path, b, 0o600)
}

// releaseMemory restituisce al sistema la memoria libera ogni minuto: dopo un picco di carico il
// runtime la rilascia solo lentamente e la memoria residente del processo resta alta a riposo.
func releaseMemory(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			debug.FreeOSMemory()
		}
	}
}
