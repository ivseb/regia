package main

import (
	"context"
	"crypto/rand"
	"errors"
	"flag"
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

	authSvc := auth.NewService(rt.db, cfg.SessionTTL)
	var oidcClient *auth.OIDC
	var stateKey []byte
	if cfg.OIDC.Enabled() {
		oidcClient = auth.NewOIDC(cfg.OIDC, nil)
		authSvc.DisablePasswordLogin(cfg.OIDC.Only)
		if stateKey, err = loadKey(filepath.Join(cfg.DataDir, "keys", "oidc-state.key")); err != nil {
			return err
		}
		log.Info("accesso unico OIDC attivo", "issuer", cfg.OIDC.Issuer, "solo_sso", cfg.OIDC.Only)
	}
	eng := engine.New()
	approvals := approval.Register(eng)
	demandSvc := demand.Register(eng, approvals)
	archSvc := architecture.Register(eng)
	// Valutazioni: fatti, azioni delle regole e job degli SLA.
	reviewSvc := reviews.Register(eng)
	// Avanzamento: campi di query del cruscotto e promemoria dei report.
	reportSvc := report.Register(eng)
	// Requisiti e deroghe: fatti, gate di rilascio, azioni e scadenze.
	reqSvc := requirements.Register(eng, approvals)
	// DevSecOps: implementa l'Ingestor del contratto neutro (API di push e
	// connettori), fatti sull'applicazione e sulla richiesta, evidenze per i requisiti.
	dsoSvc := devsecops.Register(eng, reqSvc)
	// Knowledge: documento controllato, revisioni periodiche dei documenti.
	kbSvc := knowledge.Register(eng, approvals)
	// Rischi, fornitori ICT e incidenti: fatti, azioni, accettazione e scadenze.
	riskSvc := risk.Register(eng, approvals)
	// Conformità: fatti del controllo e ricalcolo orario dell'applicabilità.
	grcSvc := grc.Register(eng)
	// Chiave applicativa (<data>/keys/secrets.key): cifra i segreti MFA e dei webhook.
	// Va nel backup insieme al database: senza, quei segreti non si decifrano più.
	key, err := secretbox.LoadKey(filepath.Join(cfg.DataDir, "keys", "secrets.key"))
	if err != nil {
		return err
	}
	box, err := secretbox.New(key)
	if err != nil {
		return err
	}
	authSvc.SetSecretBox(box)
	intervals := cfg.Workers
	jobs := workers{ctx: ctx, db: rt.db, log: log, enabled: intervals.Enabled}
	// Webhook in uscita: worker delle consegne con protezione SSRF.
	allowPrivate := cfg.Dev || cfg.Connectors.WebhookAllowPrivate
	hooks := webhooks.New(webhooks.Options{DB: rt.db, Eng: eng, Box: box, AllowPrivate: allowPrivate, BaseURL: cfg.Collab.BaseURL, Log: log})
	jobs.start(intervals.Webhook, hooks.Run)
	if allowPrivate && !cfg.Dev {
		log.Warn("webhook verso indirizzi interni consentiti (REGIA_WEBHOOK_ALLOW_PRIVATE): protezione SSRF disattivata")
	}
	// DevSecOps, connettore GitHub (fase 1): sincronizzazione periodica in-process. Gli
	// oggetti del contratto vanno all'Ingestor del modulo devsecops; finché non c'è (nil) il
	// connettore gira lo stesso ma non salva i dati letti.
	var dsoIngestor contract.Ingestor = dsoSvc
	ghSvc := devsecopsGitHub(rt.db, box, cfg, dsoIngestor, log)
	jobs.start(intervals.GitHub, ghSvc.Run)
	// DevSecOps, connettore GitLab (fase 5b): stesso schema, stesso Ingestor.
	glSvc := devsecopsGitLab(rt.db, box, cfg, dsoIngestor, log)
	jobs.start(intervals.GitLab, glSvc.Run)
	// DevSecOps, connettore Gitea: stesso schema, stesso Ingestor.
	gtSvc := devsecopsGitea(rt.db, box, cfg, dsoIngestor, log)
	jobs.start(intervals.Gitea, gtSvc.Run)
	// DevSecOps, connettore ServiceNow in sola lettura: incidenti e change dei servizi CMDB associati.
	snSvc, err := devsecopsServiceNow(rt.db, box, cfg, dsoSvc, log)
	if err != nil {
		return err
	}
	jobs.start(intervals.ServiceNow, snSvc.Run)
	// DevSecOps, connettore ALM/Quality Center in sola lettura: test set, esecuzioni e difetti.
	almSvc, err := devsecopsALM(rt.db, box, cfg, log)
	if err != nil {
		return err
	}
	jobs.start(intervals.ALM, almSvc.Run)
	// DevSecOps, connettore SonarQube in sola lettura: quality gate e metriche dei progetti associati.
	sonarSvc, err := devsecopsSonar(rt.db, box, cfg, log)
	if err != nil {
		return err
	}
	jobs.start(intervals.Sonar, sonarSvc.Run)
	// Inviti e link della password per email: solo con SMTP (altrimenti link da copiare).
	var inviteMail notify.Sender
	if mc := (notify.SMTPConfig{Host: cfg.Collab.SMTPHost, Port: cfg.Collab.SMTPPort, User: cfg.Collab.SMTPUser,
		Password: cfg.Collab.SMTPPassword, From: cfg.Collab.SMTPFrom}); mc.Enabled() {
		inviteMail = notify.SMTPSender{Cfg: mc}
	}
	ocr, err := api.NewOCR(cfg.OCRURL, cfg.OCRTenant, cfg.OCRDir)
	if err != nil {
		log.Warn("OCR non disponibile, lettura locale invariata", "err", err)
	}
	setup, err := api.PrepareInitialSetup(ctx, rt.db, cfg.DataDir)
	if err != nil {
		return err
	}
	if setup != nil {
		log.Info("istanza vuota: codice di primo avvio in keys/setup.code, valido 60 minuti")
	}
	backups := cfg.Backup
	apiSrv := api.New(api.Options{BackupDir: backups.Dir,
		Setup:             setup,
		LocalBriefTenants: cfg.LocalBriefTenants,
		OCR:               ocr,
		DB:                rt.db, Auth: authSvc, Engine: eng, Approvals: approvals, Demand: demandSvc, Arch: archSvc, Log: log, Web: webui.FS(),
		Version: version, Commit: commit, SourceURL: cfg.SourceURL, Dev: cfg.Dev, SessionTTL: cfg.SessionTTL, TrustedProxies: cfg.TrustedProxies,
		FilesDir: filepath.Join(cfg.DataDir, "files"), MaxUploadBytes: int64(cfg.Collab.MaxUploadMB) << 20,
		OIDC: oidcClient, StateKey: stateKey,
		Reviews: reviewSvc, Requirements: reqSvc,
		Report:    reportSvc,
		Devsecops: dsoSvc,
		SecretBox: box, Webhooks: hooks, InviteMail: inviteMail, BaseURL: cfg.Collab.BaseURL,
		Knowledge: kbSvc,
		GitHub:    ghSvc, DevSecOpsIngestor: dsoIngestor, ConnectorAllowPrivate: cfg.Connectors.AllowPrivate,
		GitLab:             glSvc,
		Gitea:              gtSvc,
		ServiceNow:         snSvc,
		ALM:                almSvc,
		SkipImportRecovery: !intervals.Enabled,
		Sonar:              sonarSvc,
		Risk:               riskSvc,
		GRC:                grcSvc,
		// Import di progetti: connettori verso Jira o YouTrack nella rete interna solo se consentito.
		ImportAllowPrivate: cfg.Connectors.ImportAllowPrivate,
	})
	// AI: conservazione delle conversazioni (retention_days del tenant, 90 di default).
	jobs.withLog(intervals.AIRetention, apiSrv.AI().Run)
	// Wiki personali: aggiornamento con l'AI per chi l'ha acceso o l'ha chiesto.
	jobs.withLog(intervals.Wiki, apiSrv.AI().RunWiki)
	jobs.withDB(intervals.GRC, grcSvc.RunRecompute)
	// Metriche DORA: ricalcolo orario dei punti di metric_points (DevSecOps, fase 5a).
	jobs.withDB(intervals.DORA, dsoSvc.RunDora)
	// Test di sicurezza: scadenze secondo la criticità, avviso una volta sola (sectest/cadence.go).
	jobs.withDB(intervals.SecurityCadence, apiSrv.Sectest().RunCadence)
	jobs.withDB(intervals.ReviewSLA, reviewSvc.RunSLA)
	// Approvazioni ferme oltre la scadenza dell'iter: escalation una volta sola (approval/reminders.go).
	jobs.withDB(intervals.Approval, approvals.RunDeadlines)
	jobs.withDB(intervals.TestingCondition, testmgmt.RunConditionReminders)
	jobs.withDB(intervals.Report, reportSvc.RunReminders)
	// Campagna di demand: solleciti 7 e 1 giorno prima delle scadenze per gruppo.
	jobs.withDB(intervals.DemandCampaign, apiSrv.Campaigns().RunReminders)
	// Indicatori: calcolo giornaliero del periodo corrente e chiusura del precedente.
	jobs.withDB(intervals.Indicators, reportSvc.RunIndicators)
	// Versioni dei processi programmate: alla data di entrata in vigore la precedente diventa deprecata e
	// le richieste previste dalla regola di transizione migrano.
	jobs.withDB(intervals.Process, eng.RunVersions)
	jobs.withDB(intervals.Requirement, reqSvc.RunExpiry)
	jobs.withDB(intervals.Knowledge, kbSvc.RunReminders)
	// Revisione degli accessi: scadenze, promemoria delle campagne, segnalazioni all'IdP verificate.
	jobs.withLog(intervals.Access, apiSrv.Access().Run)
	// Riorganizzazioni programmate: si applicano nel giorno di efficacia.
	jobs.withDB(intervals.Reorg, reorg.RunDue)
	jobs.withDB(intervals.Emergency, emergency.RunEnded)
	jobs.withDB(intervals.Risk, riskSvc.RunDeadlines)
	// Esiti promessi dagli organi (agenda prenotabile): sollecito il giorno prima e il giorno dopo.
	jobs.withDB(intervals.Booking, apiSrv.Governance().RunBookingReminders)
	// Automazioni: regole dei processi a tempo e periodiche (docs/development/automations.md).
	jobs.withDB(intervals.Automation, eng.RunAutomations)
	// Vulnerabilità governate: scadenze, eccezioni scadute ed escalation.
	jobs.withDB(intervals.Vulnerability, dsoSvc.RunVulnerabilities)
	// Anche una replica solo HTTP accoda le notifiche per la replica che invia.
	if inviteMail != nil {
		notify.EnableEmail(true)
		jobs.start(cfg.Collab.MailInterval, func(ctx context.Context, interval time.Duration) {
			log.Info("email delle notifiche attive", "smtp", cfg.Collab.SMTPHost, "interval", interval.String())
			notify.NewMailer(rt.db, inviteMail, interval, cfg.Collab.BaseURL, log).Run(ctx)
		})
	}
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
