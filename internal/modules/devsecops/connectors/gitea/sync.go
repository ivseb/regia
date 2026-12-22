package gitea

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/commitsync"
	"regia/internal/modules/devsecops/connectors/gitea/giteaapi"
	"regia/internal/modules/devsecops/connectors/gitea/internal/giteasql"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Sincronizzazione: stesso schema del connettore GitHub. Il job in-process (Run) è il
// meccanismo principale perché nelle reti aziendali i webhook spesso non arrivano;
// «Sincronizza ora» e i webhook avviano la stessa procedura, eventualmente limitata (Scope).
//
//   - Incrementale: cursori per repository (Release già lette con la loro impronta, stato
//     già visto di ogni deployment, ultima pipeline del branch predefinito già riportata).
//     Gli oggetti di un repository e i suoi cursori si salvano nella stessa transazione.
//   - Idempotente: rileggere lo stesso dato non produce oggetti nuovi (cursori) e, se
//     capita (sincronizzazione completa, webhook ripetuti), l'Ingestor lo riconosce.
//   - Limiti di velocità: il client aspetta fino a MaxWait; oltre, la sincronizzazione si
//     ferma con lo stato rate_limited e riprende dopo il reset.
//   - Una sola sincronizzazione per integrazione alla volta (lease nel database).

// Scope limita una sincronizzazione; tutto falso = tutto.
type Scope struct {
	RepoIDs  []string `json:"repos,omitempty"`
	Releases bool     `json:"releases,omitempty"`
	Checks   bool     `json:"checks,omitempty"`
	Commits  bool     `json:"commits,omitempty"`
	Discover bool     `json:"discover,omitempty"`
	// Full ignora i cursori e rilegge tutto (l'Ingestor scarta i doppioni).
	Full bool `json:"full,omitempty"`
}

func (sc Scope) all() bool { return !sc.Releases && !sc.Checks && !sc.Commits && !sc.Discover }

func (sc Scope) normalized() Scope {
	if sc.all() {
		sc.Releases, sc.Checks, sc.Commits, sc.Discover = true, true, true, len(sc.RepoIDs) == 0
	}
	return sc
}

func (sc Scope) label() string {
	if sc.all() || (sc.Releases && sc.Checks && sc.Commits && sc.Discover) {
		if sc.Full {
			return "completa"
		}
		return "tutto"
	}
	var parts []string
	for k, on := range map[string]bool{"release": sc.Releases, "controlli": sc.Checks, "commit": sc.Commits, "repository": sc.Discover} {
		if on {
			parts = append(parts, k)
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}

// Stats sono i numeri di una sincronizzazione.
type Stats struct {
	Repos       int `json:"repos"`
	Discovered  int `json:"discovered,omitempty"`
	NewRepos    int `json:"new_repos,omitempty"`
	Releases    int `json:"releases"`
	SBOMs       int `json:"sboms"`
	VulnReports int `json:"vuln_reports"`
	CheckRuns   int `json:"check_runs"`
	Commits     int `json:"commits"`
	// DependencyUpdates: aggiornamenti delle dipendenze aperti consegnati (pull request dei robot),
	// solo quando l'elenco di un repository è cambiato.
	DependencyUpdates int      `json:"dependency_updates,omitempty"`
	Attachments       int      `json:"attachments"`
	Requests          int      `json:"requests"`
	ProfileVersion    int      `json:"profile_version,omitempty"`
	DurationMS        int64    `json:"duration_ms"`
	Errors            []string `json:"errors,omitempty"`
	Warnings          []string `json:"warnings,omitempty"`
}

func (st *Stats) warn(msg string) {
	if len(st.Warnings) < 30 && !slices.Contains(st.Warnings, msg) {
		st.Warnings = append(st.Warnings, msg)
	}
}

func (st *Stats) fail(msg string) {
	if len(st.Errors) < 30 {
		st.Errors = append(st.Errors, msg)
	}
}

// Run è una sincronizzazione nello storico.
type Run struct {
	ID         string     `json:"id"`
	Trigger    string     `json:"trigger"`
	Scope      string     `json:"scope"`
	Status     string     `json:"status"`
	Stats      Stats      `json:"stats"`
	Error      *string    `json:"error"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

type repoCursors struct {
	Releases   map[string]string `json:"releases,omitempty"`
	ChecksMark string            `json:"checks_mark,omitempty"`
	Commits    commitsync.Cursor `json:"commits,omitzero"`
	// Updates sono le impronte, per motore, delle pull request aperte dei robot delle dipendenze
	// consegnate l'ultima volta: uguale, quel motore non si consegna di nuovo.
	Updates map[string]string `json:"updates,omitempty"`
	// RenovateSHA è la testa del ramo principale all'ultima lettura del file di Renovate: il file
	// si rilegge solo quando il ramo cambia.
	RenovateSHA string `json:"renovate_sha,omitempty"`
	// Branches è l'impronta dei rami consegnati l'ultima volta; PullChecks, per pull request, il commit di cui
	// si conosce l'esito definitivo; HeadSHA e HeadAt sono la testa del ramo principale e la sua data.
	Branches   string            `json:"branches,omitempty"`
	PullChecks map[string]string `json:"pull_checks,omitempty"`
	HeadSHA    string            `json:"head_sha,omitempty"`
	HeadAt     time.Time         `json:"head_at,omitzero"`
}

type claim struct {
	runID, tenantID, integrationID, trigger string
	scope                                   Scope
	actor                                   Actor
}

const leaseMinutes = 15

func (s *Service) claim(ctx context.Context, tenantID, integrationID, trigger string, sc Scope, a Actor) (*claim, error) {
	c := &claim{runID: db.NewID(), tenantID: tenantID, integrationID: integrationID, trigger: trigger, scope: sc, actor: a}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := giteasql.New(tx)
		active, err := q.IntegrationActive(ctx, integrationID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !active {
			return &Error{Status: 409, Code: "integration.inactive", Msg: "integrazione disattivata: riattivala per sincronizzare"}
		}
		n, err := q.ClaimSyncState(ctx, giteasql.ClaimSyncStateParams{IntegrationID: integrationID, LeaseMinutes: leaseMinutes})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrBusy
		}
		return q.InsertSyncRun(ctx, giteasql.InsertSyncRunParams{ID: c.runID, IntegrationID: integrationID, Trigger: trigger, Scope: sc.label()})
	})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// SyncNow avvia una sincronizzazione in background e restituisce l'id dell'esecuzione.
func (s *Service) SyncNow(ctx context.Context, a Actor, integrationID string, full bool) (string, error) {
	if !validID(integrationID) {
		return "", ErrNotFound
	}
	c, err := s.claim(ctx, a.TenantID, integrationID, "manual", Scope{Full: full}, a)
	if err != nil {
		return "", err
	}
	if err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.gitea.sync", "integration", integrationID, syncAudit{Full: full, Run: c.runID})
	}); err != nil {
		return "", err
	}
	s.background(c)
	return c.runID, nil
}

func (s *Service) background(c *claim) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		ctx, cancel := context.WithTimeout(context.Background(), 2*leaseMinutes*time.Minute)
		defer cancel()
		s.execute(ctx, c)
	}()
}

// Run esegue le sincronizzazioni dovute a intervalli regolari, finché ctx non è chiuso.
func (s *Service) Run(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			s.WaitIdle()
			return
		case <-t.C:
			if n, err := telemetry.Run(ctx, "gitea_sync", s.RunDue); err != nil {
				s.o.Log.Warn("connettore Gitea", "error", err)
			} else if n > 0 {
				s.o.Log.Debug("connettore Gitea: sincronizzazioni eseguite", "count", n)
			}
		}
	}
}

// RunDue esegue, una dopo l'altra, le sincronizzazioni dovute di tutti i tenant.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	list, err := giteasql.New(s.o.DB.Owner).DueIntegrations(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, d := range list {
		if ctx.Err() != nil {
			break
		}
		c, err := s.claim(ctx, d.TenantID, d.ID, "schedule", Scope{}, Actor{TenantID: d.TenantID})
		if errors.Is(err, ErrBusy) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		s.execute(ctx, c)
		n++
	}
	return n, errors.Join(errs...)
}

// SyncScoped esegue subito una sincronizzazione limitata (webhook); se ce n'è già una in
// corso, anticipa la prossima pianificata.
func (s *Service) SyncScoped(ctx context.Context, tenantID, integrationID string, sc Scope, background bool) error {
	c, err := s.claim(ctx, tenantID, integrationID, "webhook", sc, Actor{TenantID: tenantID})
	if errors.Is(err, ErrBusy) {
		return s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			return giteasql.New(tx).ExpediteSync(ctx, integrationID)
		})
	}
	if err != nil {
		return err
	}
	if background {
		s.background(c)
		return nil
	}
	s.execute(ctx, c)
	return nil
}

type syncInput struct {
	it      *Integration
	sec     secrets
	def     *profile.Definition
	version int
	repos   []repoRow
	verdict string
	env     string
}

func (s *Service) loadInput(ctx context.Context, tenantID, integrationID string, ids []string) (*syncInput, error) {
	in := &syncInput{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if in.it, in.sec, err = s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		if in.def, in.version, err = definitionFor(ctx, tx, in.it.Config.ProfileID); err != nil {
			return err
		}
		all, err := giteasql.New(tx).ConfirmedRepos(ctx, integrationID)
		if err != nil {
			return err
		}
		for _, x := range all {
			if len(ids) == 0 || slices.Contains(ids, x.ID) {
				in.repos = append(in.repos, repoRowOf(giteasql.ReposRow(x)))
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	in.verdict, in.env = in.it.Config.VerdictCheck, in.it.Config.ReleaseEnvironment
	return in, nil
}

// execState raccoglie l'esito di una sincronizzazione mentre i passi la portano avanti.
type execState struct {
	st        Stats
	status    string
	errMsg    string
	rate      *ghapi.RateLimit
	rateReset time.Time
}

// stop registra l'errore e dice se è tale da fermare il ciclo sui repository.
func (ex *execState) stop(err error) bool {
	if reset, ok := giteaapi.IsRateLimited(err); ok {
		ex.status, ex.errMsg, ex.rateReset = "rate_limited", err.Error(), reset
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		ex.status, ex.errMsg = "error", "sincronizzazione interrotta: "+err.Error()
		return true
	}
	return false
}

func (s *Service) execute(ctx context.Context, c *claim) {
	start := s.o.Now()
	ex := &execState{status: "ok"}
	sc := c.scope.normalized()

	s.syncClaimed(ctx, c, sc, ex)

	// Prima sincronizzazione riuscita: le metriche DORA si calcolano subito (poi ogni ora).
	if ex.status == "ok" || ex.status == "partial" {
		if err := commitsync.RecomputeFirst(context.WithoutCancel(ctx), s.o.DB, c.tenantID, s.o.Ingestor); err != nil {
			ex.st.warn("metriche DORA non ricalcolate: " + err.Error())
		}
	}
	if ex.status == "ok" && len(ex.st.Errors) > 0 {
		ex.status = "partial"
		ex.errMsg = ex.st.Errors[0]
	}
	ex.st.DurationMS = s.o.Now().Sub(start).Milliseconds()
	s.finish(context.WithoutCancel(ctx), c, ex.st, ex.status, ex.errMsg, ex.rate, ex.rateReset)
}

// syncClaimed esegue la lettura vera e propria; il defer che salva limiti e richieste del
// client scatta qui, prima che execute chiuda il resoconto.
func (s *Service) syncClaimed(ctx context.Context, c *claim, sc Scope, ex *execState) {
	in, err := s.loadInput(ctx, c.tenantID, c.integrationID, sc.RepoIDs)
	if err != nil {
		ex.status, ex.errMsg = "error", err.Error()
		return
	}
	ex.st.ProfileVersion = in.version
	cl, err := s.client(in.it.Config, in.sec)
	if err != nil {
		ex.status, ex.errMsg = "error", "configurazione: "+err.Error()
		return
	}
	defer func() {
		r := cl.Rate()
		if r.Limit > 0 {
			ex.rate = &r
		}
		ex.st.Requests = cl.Requests()
	}()
	if sc.Discover && s.discoverStep(ctx, c, sc, ex, in, cl) {
		return
	}
	for _, r := range in.repos {
		if ctx.Err() != nil {
			ex.stop(ctx.Err())
			return
		}
		ex.st.Repos++
		if s.syncOneRepo(ctx, c, sc, ex, in, cl, r) {
			return
		}
	}
}

// discoverStep cerca i repository nuovi; restituisce true se la sincronizzazione va chiusa.
func (s *Service) discoverStep(ctx context.Context, c *claim, sc Scope, ex *execState, in *syncInput, cl *giteaapi.Client) bool {
	res, err := s.discover(ctx, c.tenantID, in.it, cl)
	if err != nil {
		if ex.stop(err) {
			return true
		}
		ex.st.fail("scoperta dei repository: " + err.Error())
		return false
	}
	ex.st.Discovered, ex.st.NewRepos = res.Found, res.New
	if in2, err := s.loadInput(ctx, c.tenantID, c.integrationID, sc.RepoIDs); err == nil {
		in.repos = in2.repos // i repository scomparsi non si sincronizzano più
	}
	return false
}

// syncOneRepo legge e archivia un repository e somma i suoi numeri; restituisce true se la
// sincronizzazione va chiusa (un errore che non la ferma passa al repository successivo).
func (s *Service) syncOneRepo(ctx context.Context, c *claim, sc Scope, ex *execState, in *syncInput, cl *giteaapi.Client, r repoRow) bool {
	st := &ex.st
	objs, cur, err := s.syncRepo(ctx, cl, in, r, sc)
	for _, w := range objs.warnings {
		st.warn(r.FullName + ": " + w)
	}
	if err != nil {
		s.repoError(ctx, c.tenantID, r.ID, err)
		if ex.stop(err) {
			return true
		}
		st.fail(r.FullName + ": " + err.Error())
		return false
	}
	linked, err := s.ingestRepo(ctx, c, r, objs, cur)
	if err != nil {
		s.repoError(ctx, c.tenantID, r.ID, err)
		st.fail(r.FullName + ": archiviazione: " + err.Error())
		return false
	}
	st.Releases += len(objs.releases)
	for _, ro := range objs.releases {
		if ro.SBOM != nil {
			st.SBOMs++
		}
		if ro.Vulns != nil {
			st.VulnReports++
		}
	}
	st.Attachments += objs.attachments
	if objs.checkRun != nil {
		st.CheckRuns++
	}
	st.Commits += linked
	for _, u := range objs.updates {
		st.DependencyUpdates += len(u.Updates)
	}
	return false
}

func (s *Service) repoError(ctx context.Context, tenantID, id string, err error) {
	_ = s.o.DB.InTenant(context.WithoutCancel(ctx), tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		msg := clip.Runes(err.Error(), 1000)
		return giteasql.New(tx).SetRepoError(ctx, giteasql.SetRepoErrorParams{ID: id, LastError: &msg})
	})
}

func (s *Service) finish(ctx context.Context, c *claim, st Stats, status, errMsg string, rate *ghapi.RateLimit, reset time.Time) {
	statsJSON, _ := json.Marshal(st)
	var rateJSON []byte
	if rate != nil {
		rateJSON, _ = json.Marshal(rate)
	}
	var errp *string
	if errMsg != "" {
		e := clip.Runes(errMsg, 2000)
		errp = &e
	}
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := giteasql.New(tx)
		interval, err := q.IntegrationInterval(ctx, c.integrationID)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil // integrazione cancellata durante la sincronizzazione
			}
			return err
		}
		next := s.o.Now().Add(time.Duration(interval) * time.Minute)
		if !reset.IsZero() && reset.Add(time.Minute).After(next) {
			next = reset.Add(time.Minute)
		}
		// Una sincronizzazione mirata (webhook) non sposta quella pianificata.
		keepNext := c.trigger == "webhook" && reset.IsZero()
		if err := q.FinishSyncState(ctx, giteasql.FinishSyncStateParams{IntegrationID: c.integrationID, Status: status, Error: errp,
			RateLimit: rateJSON, NextRunAt: next, KeepNext: keepNext}); err != nil {
			return err
		}
		if err := q.FinishSyncRun(ctx, giteasql.FinishSyncRunParams{ID: c.runID, Status: status, Stats: statsJSON, Error: errp}); err != nil {
			return err
		}
		return q.PruneSyncRuns(ctx, c.integrationID)
	})
	if err != nil {
		s.o.Log.Warn("connettore Gitea: esito della sincronizzazione non salvato", "integration", c.integrationID, "error", err)
	}
}

// Runs elenca le ultime sincronizzazioni di un'integrazione.
func (s *Service) Runs(ctx context.Context, tenantID, integrationID string) ([]Run, error) {
	out := []Run{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := giteasql.New(tx).SyncRuns(ctx, integrationID)
		if err != nil {
			return err
		}
		for _, r := range rows {
			run := Run{ID: r.ID, Trigger: r.Trigger, Scope: r.Scope, Status: r.Status, Error: r.Error, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt}
			_ = json.Unmarshal(r.Stats, &run.Stats)
			out = append(out, run)
		}
		return nil
	})
	if out == nil {
		out = []Run{}
	}
	return out, err
}
