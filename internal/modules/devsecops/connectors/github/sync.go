package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/commitsync"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

// Sincronizzazione: il job in-process (Run) è il meccanismo principale, perché nelle reti
// aziendali i webhook spesso non arrivano; "Sincronizza ora" e i webhook avviano la stessa
// procedura, eventualmente limitata (Scope).
//
//   - Incrementale: cursori per repository (Release già lette con la loro impronta,
//     ultimo stato visto di ogni deployment, commit dei check run già riportato) e per
//     repository GitOps (commit del branch, sha di ogni file degli ambienti). Gli oggetti di
//     un repository e i suoi cursori si salvano nella stessa transazione: un errore non fa
//     avanzare i cursori, e la volta dopo si riprova.
//   - Idempotente: rileggere lo stesso dato non produce oggetti nuovi (cursori) e, se
//     capita (sincronizzazione completa, webhook ripetuti), l'Ingestor lo riconosce.
//   - Limiti di velocità: il client aspetta fino a MaxWait; oltre, la sincronizzazione si
//     ferma con lo stato rate_limited e riprende dopo il reset.
//   - Una sola sincronizzazione per integrazione alla volta (lease nel database, valido
//     anche con più processi).

// Scope limita una sincronizzazione; tutto falso = tutto.
type Scope struct {
	RepoIDs     []string `json:"repos,omitempty"`
	Releases    bool     `json:"releases,omitempty"`
	Deployments bool     `json:"deployments,omitempty"`
	Checks      bool     `json:"checks,omitempty"`
	Commits     bool     `json:"commits,omitempty"`
	GitOps      bool     `json:"gitops,omitempty"`
	Discover    bool     `json:"discover,omitempty"`
	// Full ignora i cursori e rilegge tutto (l'Ingestor scarta i doppioni).
	Full bool `json:"full,omitempty"`
}

func (sc Scope) all() bool {
	return !sc.Releases && !sc.Deployments && !sc.Checks && !sc.Commits && !sc.GitOps && !sc.Discover
}

func (sc Scope) normalized() Scope {
	if sc.all() {
		sc.Releases, sc.Deployments, sc.Checks, sc.Commits, sc.GitOps, sc.Discover = true, true, true, true, true, len(sc.RepoIDs) == 0
	}
	return sc
}

func (sc Scope) label() string {
	if sc.all() || (sc.Releases && sc.Deployments && sc.Checks && sc.Commits && sc.GitOps && sc.Discover) {
		if sc.Full {
			return "completa"
		}
		return "tutto"
	}
	var parts []string
	for k, on := range map[string]bool{"release": sc.Releases, "deployment": sc.Deployments, "controlli": sc.Checks, "commit": sc.Commits, "gitops": sc.GitOps, "repository": sc.Discover} {
		if on {
			parts = append(parts, k)
		}
	}
	slices.Sort(parts)
	return strings.Join(parts, ", ")
}

// Stats sono i numeri di una sincronizzazione.
type Stats struct {
	Repositories  int `json:"repositories"`
	Discovered    int `json:"discovered,omitempty"`
	NewRepos      int `json:"new_repositories,omitempty"`
	Releases      int `json:"releases"`
	SBOMs         int `json:"sboms"`
	VulnReports   int `json:"vuln_reports"`
	Deployments   int `json:"deployments"`
	GitOpsDeploys int `json:"gitops_deployments"`
	CheckRuns     int `json:"check_runs"`
	Commits       int `json:"commits"`
	// DependencyUpdates: aggiornamenti delle dipendenze aperti consegnati (pull request dei robot),
	// solo quando l'elenco di un repository è cambiato.
	DependencyUpdates int      `json:"dependency_updates,omitempty"`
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
	Releases    map[string]string `json:"releases,omitempty"`
	Deployments map[string]string `json:"deployments,omitempty"`
	ChecksSHA   string            `json:"checks_sha,omitempty"`
	Commits     commitsync.Cursor `json:"commits,omitzero"`
	// Updates sono le impronte, per motore, delle pull request aperte dei robot delle dipendenze
	// consegnate l'ultima volta: uguale, quel motore non si consegna di nuovo.
	Updates map[string]string `json:"updates,omitempty"`
	// RenovateSHA è la testa del ramo principale all'ultima lettura del file di Renovate: il file
	// si rilegge solo quando il ramo cambia.
	RenovateSHA string `json:"renovate_sha,omitempty"`
	// Workflows è l'impronta dell'elenco dei workflow consegnato l'ultima volta (workflows.go).
	Workflows string `json:"workflows,omitempty"`
	// Branches è l'impronta dei rami consegnati l'ultima volta; PullChecks, per pull request, il commit di cui
	// si conosce l'esito definitivo; HeadSHA e HeadAt sono la testa del ramo principale e la sua data.
	Branches   string            `json:"branches,omitempty"`
	PullChecks map[string]string `json:"pull_checks,omitempty"`
	HeadSHA    string            `json:"head_sha,omitempty"`
	HeadAt     time.Time         `json:"head_at,omitzero"`
}

type gitopsCursor struct {
	Branch string            `json:"branch,omitempty"`
	Head   string            `json:"head,omitempty"`
	Files  map[string]string `json:"files,omitempty"`
	// Index è l'impronta dei servizi associati: se cambia (un repository appena
	// confermato) i file si rileggono tutti, anche se non sono cambiati.
	Index string `json:"index,omitempty"`
}

type stateCursors struct {
	GitOps map[string]gitopsCursor `json:"gitops,omitempty"`
}

// claim è una sincronizzazione che ha ottenuto il lease.
type claim struct {
	runID, tenantID, integrationID, trigger string
	scope                                   Scope
	actor                                   Actor
}

const leaseMinutes = 15

func (s *Service) claim(ctx context.Context, tenantID, integrationID, trigger string, sc Scope, a Actor) (*claim, error) {
	c := &claim{runID: db.NewID(), tenantID: tenantID, integrationID: integrationID, trigger: trigger, scope: sc, actor: a}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := githubsql.New(tx)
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
		n, err := q.ClaimSyncLease(ctx, githubsql.ClaimSyncLeaseParams{IntegrationID: integrationID, LeaseMinutes: leaseMinutes})
		if err != nil {
			return err
		}
		if n == 0 {
			return ErrBusy
		}
		return q.InsertSyncRun(ctx, githubsql.InsertSyncRunParams{ID: c.runID, IntegrationID: integrationID, Trigger: trigger, Scope: sc.label()})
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
		return audited(ctx, tx, a, "devsecops.github.sync", "integration", integrationID, syncRequestAudit{Full: full, Run: c.runID})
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
	defer s.index.flush()
	for {
		select {
		case <-ctx.Done():
			s.WaitIdle()
			return
		case <-t.C:
			s.index.flush()
			if n, err := telemetry.Run(ctx, "github_sync", s.RunDue); err != nil {
				s.o.Log.Warn("connettore GitHub", "error", err)
			} else if n > 0 {
				s.o.Log.Debug("connettore GitHub: sincronizzazioni eseguite", "count", n)
			}
			// Stato delle pull request di adozione aperte da Regia (adopt.go).
			if _, err := telemetry.Run(ctx, "github_adoptions", s.SyncAdoptionsDue); err != nil {
				s.o.Log.Warn("connettore GitHub: pull request di adozione", "error", err)
			}
		}
	}
}

// RunDue esegue, una dopo l'altra, le sincronizzazioni dovute di tutti i tenant.
func (s *Service) RunDue(ctx context.Context) (int, error) {
	// Solo l'elenco passa dal ruolo di piattaforma; il resto gira sotto RLS.
	list, err := githubsql.New(s.o.DB.Owner).DueIntegrations(ctx)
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
			return githubsql.New(tx).RunSyncNow(ctx, integrationID)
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

// syncInput è ciò che serve a una sincronizzazione, letto all'inizio.
type syncInput struct {
	it       *Integration
	sec      secrets
	def      *profile.Definition
	version  int
	repos    []repoRow
	all      []repoRow // tutti i confermati (per associare i servizi GitOps)
	cursors  stateCursors
	verdict  string
	env      string
	gitRepos []string
}

func (s *Service) loadInput(ctx context.Context, tenantID, integrationID string, repoIDs []string) (*syncInput, error) {
	in := &syncInput{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		if in.it, in.sec, err = s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		if in.def, in.version, err = definitionFor(ctx, tx, in.it.Config.ProfileID); err != nil {
			return err
		}
		if in.all, err = confirmedRepos(ctx, tx, integrationID); err != nil {
			return err
		}
		for _, r := range in.all {
			if len(repoIDs) == 0 || slices.Contains(repoIDs, r.ID) {
				in.repos = append(in.repos, r)
			}
		}
		raw, err := githubsql.New(tx).SyncStateCursors(ctx, integrationID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		_ = json.Unmarshal(raw, &in.cursors)
		return nil
	})
	if err != nil {
		return nil, err
	}
	in.verdict = in.it.Config.VerdictCheck
	in.env = in.it.Config.ReleaseEnvironment
	in.gitRepos = in.it.Config.GitOpsRepositories
	if len(in.gitRepos) == 0 && in.def != nil && in.def.GitOps != nil {
		in.gitRepos = in.def.GitOps.Repositories
	}
	return in, nil
}

// syncRun è lo stato di una sincronizzazione in corso: il resoconto e l'esito da salvare alla fine.
type syncRun struct {
	st         Stats
	status     string
	errMsg     string
	rate       *ghapi.RateLimit
	rateReset  time.Time
	newCursors *stateCursors
}

// stop dice se l'errore interrompe la sincronizzazione (limite di velocità, scadenza, annullamento) e ne registra l'esito.
func (run *syncRun) stop(err error) bool {
	if reset, ok := ghapi.IsRateLimited(err); ok {
		run.status, run.errMsg, run.rateReset = "rate_limited", err.Error(), reset
		return true
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		run.status, run.errMsg = "error", "sincronizzazione interrotta: "+err.Error()
		return true
	}
	return false
}

// execute esegue una sincronizzazione già reclamata e ne registra l'esito.
func (s *Service) execute(ctx context.Context, c *claim) {
	start := s.o.Now()
	run := &syncRun{status: "ok"}
	sc := c.scope.normalized()

	s.runSteps(ctx, c, sc, run)

	// Prima sincronizzazione riuscita: le metriche DORA si calcolano subito (poi ogni ora).
	if run.status == "ok" || run.status == "partial" {
		if err := commitsync.RecomputeFirst(context.WithoutCancel(ctx), s.o.DB, c.tenantID, s.o.Ingestor); err != nil {
			run.st.warn("metriche DORA non ricalcolate: " + err.Error())
		}
	}
	if run.status == "ok" && len(run.st.Errors) > 0 {
		run.status = "partial"
		run.errMsg = run.st.Errors[0]
	}
	run.st.DurationMS = s.o.Now().Sub(start).Milliseconds()
	s.finish(context.WithoutCancel(ctx), c, run.st, run.status, run.errMsg, run.rate, run.rateReset, run.newCursors)
}

// runSteps legge l'input, apre il client e percorre scoperta, repository e GitOps; si ferma al primo errore che interrompe.
func (s *Service) runSteps(ctx context.Context, c *claim, sc Scope, run *syncRun) {
	in, err := s.loadInput(ctx, c.tenantID, c.integrationID, sc.RepoIDs)
	if err != nil {
		run.status, run.errMsg = "error", err.Error()
		return
	}
	run.st.ProfileVersion = in.version
	cl, err := s.client(c.integrationID, in.it.Config, in.sec)
	if err != nil {
		run.status, run.errMsg = "error", "configurazione: "+err.Error()
		return
	}
	defer func() {
		r := cl.Rate()
		if r.Limit > 0 {
			run.rate = &r
		}
		run.st.Requests = cl.Requests()
	}()
	if sc.Discover && s.discoverStep(ctx, c, sc, in, cl, run) {
		return
	}
	if s.syncRepos(ctx, c, sc, in, cl, run) {
		return
	}
	if sc.GitOps && len(in.gitRepos) > 0 {
		s.syncGitOpsRepos(ctx, c, sc, in, cl, run)
	}
}

// discoverStep cerca i repository nuovi; true se un errore interrompe la sincronizzazione.
func (s *Service) discoverStep(ctx context.Context, c *claim, sc Scope, in *syncInput, cl *ghapi.Client, run *syncRun) bool {
	res, err := s.discover(ctx, c.tenantID, in.it, cl)
	if err != nil {
		if run.stop(err) {
			return true
		}
		run.st.fail("scoperta dei repository: " + err.Error())
		return false
	}
	run.st.Discovered, run.st.NewRepos = res.Found, res.New
	// Repository scomparsi: non si sincronizzano più.
	if in2, err := s.loadInput(ctx, c.tenantID, c.integrationID, sc.RepoIDs); err == nil {
		in.repos, in.all = in2.repos, in2.all
	}
	return false
}

// syncRepos legge e archivia i repository uno alla volta; un errore su uno non ferma gli altri
// salvo limite di velocità o interruzione (true).
func (s *Service) syncRepos(ctx context.Context, c *claim, sc Scope, in *syncInput, cl *ghapi.Client, run *syncRun) bool {
	st := &run.st
	for _, r := range in.repos {
		if ctx.Err() != nil {
			run.stop(ctx.Err())
			return true
		}
		if !r.syncEnabled() {
			continue
		}
		st.Repositories++
		objs, cur, warns, err := s.syncRepo(ctx, cl, in, r, sc)
		for _, w := range warns {
			st.warn(r.FullName + ": " + w)
		}
		if err != nil {
			s.repoError(ctx, c.tenantID, r.ID, err)
			if run.stop(err) {
				return true
			}
			st.fail(r.FullName + ": " + err.Error())
			continue
		}
		linked, err := s.ingestRepo(ctx, c, r, objs, cur)
		if err != nil {
			s.repoError(ctx, c.tenantID, r.ID, err)
			st.fail(r.FullName + ": archiviazione: " + err.Error())
			continue
		}
		st.countRepo(r, objs, linked)
	}
	return false
}

// countRepo aggiunge al resoconto ciò che un repository ha consegnato.
func (st *Stats) countRepo(r repoRow, objs repoObjects, linked int) {
	if r.Role.Versions() {
		st.Releases += len(objs.releases)
	}
	for _, ro := range objs.releases {
		if ro.SBOM != nil {
			st.SBOMs++
		}
		if ro.Vulns != nil {
			st.VulnReports++
		}
	}
	st.Deployments += len(objs.deployments)
	if objs.checkRun != nil {
		st.CheckRuns++
	}
	st.Commits += linked
	for _, u := range objs.updates {
		st.DependencyUpdates += len(u.Updates)
	}
}

// syncGitOpsRepos legge i repository GitOps e salva i loro cursori nell'esito.
func (s *Service) syncGitOpsRepos(ctx context.Context, c *claim, sc Scope, in *syncInput, cl *ghapi.Client, run *syncRun) {
	st := &run.st
	if in.def == nil || in.def.GitOps == nil {
		st.warn("per leggere i repository GitOps serve un profilo con la sezione gitops")
		return
	}
	cursors := in.cursors
	if cursors.GitOps == nil {
		cursors.GitOps = map[string]gitopsCursor{}
	}
	idx := newServiceIndex(in.all)
	for _, g := range in.gitRepos {
		deps, cur, warns, err := s.syncGitOps(ctx, cl, in.def.GitOps, g, cursors.GitOps[g], sc.Full, idx)
		for _, w := range warns {
			st.warn(g + ": " + w)
		}
		if err != nil {
			if run.stop(err) {
				break
			}
			st.fail(g + ": " + err.Error())
			continue
		}
		if err := s.ingestGitOps(ctx, c, deps); err != nil {
			st.fail(g + ": archiviazione: " + err.Error())
			continue
		}
		cursors.GitOps[g] = cur
		st.GitOpsDeploys += len(deps)
	}
	run.newCursors = &cursors
}

func (s *Service) repoError(ctx context.Context, tenantID, repoID string, err error) {
	_ = s.o.DB.InTenant(context.WithoutCancel(ctx), tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		msg := clip.Runes(err.Error(), 1000)
		return githubsql.New(tx).SetRepositoryError(ctx, githubsql.SetRepositoryErrorParams{ID: repoID, LastError: &msg})
	})
}

func (s *Service) finish(ctx context.Context, c *claim, st Stats, status, errMsg string, rate *ghapi.RateLimit, reset time.Time, cursors *stateCursors) {
	statsJSON, _ := json.Marshal(st)
	var rateJSON []byte
	if rate != nil {
		rateJSON, _ = json.Marshal(rate)
	}
	var curJSON []byte
	if cursors != nil {
		curJSON, _ = json.Marshal(cursors)
	}
	var errp *string
	if errMsg != "" {
		e := clip.Runes(errMsg, 2000)
		errp = &e
	}
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := githubsql.New(tx)
		interval, err := q.IntegrationIntervalMinutes(ctx, c.integrationID)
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
		if err := q.FinishSyncState(ctx, githubsql.FinishSyncStateParams{Status: status, LastError: errp, RateLimit: rateJSON, Cursors: curJSON,
			KeepNext: keepNext, NextRunAt: next, IntegrationID: c.integrationID}); err != nil {
			return err
		}
		if err := q.FinishSyncRun(ctx, githubsql.FinishSyncRunParams{ID: c.runID, Status: status, Stats: statsJSON, Error: errp}); err != nil {
			return err
		}
		return q.PruneSyncRuns(ctx, c.integrationID)
	})
	if err != nil {
		s.o.Log.Warn("connettore GitHub: esito della sincronizzazione non salvato", "integration", c.integrationID, "error", err)
	}
}

// Runs elenca le ultime sincronizzazioni di un'integrazione.
func (s *Service) Runs(ctx context.Context, tenantID, integrationID string) ([]Run, error) {
	out := []Run{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		if _, _, err := s.load(ctx, tx, integrationID); err != nil {
			return err
		}
		rows, err := githubsql.New(tx).ListSyncRuns(ctx, integrationID)
		for _, r := range rows {
			run := Run{ID: r.ID, Trigger: r.Trigger, Scope: r.Scope, Status: r.Status, Error: r.Error, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt}
			_ = json.Unmarshal(r.Stats, &run.Stats)
			out = append(out, run)
		}
		return err
	})
	if out == nil {
		out = []Run{}
	}
	return out, err
}

// ---------------------------------------------------------------------
// Un repository
// ---------------------------------------------------------------------

type repoObjects struct {
	releases    []profile.ReleaseOutput
	deployments []contract.Deployment
	checkRun    *contract.CheckRun
	commits     []contract.Commit
	commitLog   []contract.Commit     // registro di tutti i commit letti (commitlog.go)
	workflows   *contract.WorkflowSet // i workflow del repository, se cambiati (workflows.go)
	// updates: gli aggiornamenti delle dipendenze da consegnare, un elenco per ogni motore cambiato.
	updates []contract.DependencyUpdates
	// renovate: il file di Renovate riletto e le pull request aperte (nil: niente da consegnare).
	renovate *contract.RenovateConfigRead
	// branches: il ramo principale e le pull request aperte, se cambiati; pullChecks: i loro controlli.
	branches   *contract.BranchSet
	pullChecks []contract.CheckRun
}

const maxReleasesPerSync = 50

func isSHA(s string) bool {
	if len(s) != 40 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// releaseFingerprint cambia quando cambiano gli allegati letti dal profilo (un finalize che
// completa il registro dopo la pubblicazione): la Release si rilegge.
func releaseFingerprint(r ghapi.Release, def *profile.Definition) string {
	var b strings.Builder
	b.WriteString(r.TagName)
	names := def.AssetNames()
	for _, a := range r.Assets {
		if slices.Contains(names, a.Name) {
			fmt.Fprintf(&b, "|%s@%d:%d", a.Name, a.UpdatedAt.Unix(), a.Size)
		}
	}
	return b.String()
}

// readRelease scarica gli allegati del profilo e traduce la Release. complete è falso se
// un allegato presente non si è potuto scaricare (la Release si riproverà).
func (s *Service) readRelease(ctx context.Context, cl *ghapi.Client, def *profile.Definition, svc contract.Service, full string, r ghapi.Release, env string) (profile.ReleaseOutput, bool, error) {
	in := profile.ReleaseInput{Service: svc, Tag: r.TagName, Name: r.Name, Author: r.Author.Login, URL: r.HTMLURL, Assets: map[string][]byte{}}
	if r.PublishedAt != nil {
		in.PublishedAt = *r.PublishedAt
	} else {
		in.PublishedAt = r.CreatedAt
	}
	if isSHA(r.TargetCommitish) {
		in.Commit = r.TargetCommitish
	}
	names := def.AssetNames()
	complete := true
	var warns []string
	for _, a := range r.Assets {
		in.Present = append(in.Present, a.Name)
		if !slices.Contains(names, a.Name) {
			continue
		}
		if a.Size > def.MaxAssetBytes() {
			warns = append(warns, fmt.Sprintf("allegato %s di %s troppo grande (%d MB): ignorato", a.Name, r.TagName, a.Size>>20))
			continue
		}
		b, err := cl.DownloadAsset(ctx, full, a.ID, def.MaxAssetBytes())
		if err != nil {
			if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return profile.ReleaseOutput{}, false, err
			}
			warns = append(warns, fmt.Sprintf("allegato %s di %s non scaricato: %v", a.Name, r.TagName, err))
			complete = false
			continue
		}
		in.Assets[a.Name] = b
	}
	out := def.ExtractRelease(in, env)
	out.Warnings = append(warns, out.Warnings...)
	return out, complete, nil
}

// maxBareTagsPerSync limita i tag senza Release letti a ogni giro (due chiamate ciascuno).
const maxBareTagsPerSync = 20

// bareTags legge come rilasci i tag recenti che non hanno una Release (profilo: bare_tags del
// repository). Valgono gli stessi filtri dei tag delle Release; la data è quella del commit a
// cui il tag punta. Il cursore di un tag è «tag:<nome>» con lo sha: un tag spostato si rilegge.
func (s *Service) bareTags(ctx context.Context, cl *ghapi.Client, def *profile.Definition, svc contract.Service, r repoRow, env string, full bool,
	withRelease map[string]bool, cur, next map[string]string) ([]profile.ReleaseOutput, []string, error) {
	tags, err := cl.Tags(ctx, r.FullName, 50)
	if err != nil {
		return nil, nil, fmt.Errorf("Tag: %w", err)
	}
	var found []ghapi.Release
	var warns []string
	for _, t := range tags {
		key := "tag:" + t.Name
		if withRelease[t.Name] || !def.AcceptsRepoTag(r.FullName, t.Name, false) || (!full && cur[key] == t.Commit.SHA) {
			continue
		}
		if len(found) >= maxBareTagsPerSync {
			break
		}
		// La Release può esserci ed essere fuori dalle pagine lette sopra.
		if _, err := cl.ReleaseByTag(ctx, r.FullName, t.Name); err == nil {
			next[key] = t.Commit.SHA
			continue
		} else if !ghapi.IsNotFound(err) {
			if _, limited := ghapi.IsRateLimited(err); limited || ctx.Err() != nil {
				return nil, warns, err
			}
			warns = append(warns, fmt.Sprintf("tag %s non letto: %v", t.Name, err))
			continue
		}
		at, err := cl.CommitTime(ctx, r.FullName, t.Commit.SHA)
		if err != nil || at.IsZero() {
			if _, limited := ghapi.IsRateLimited(err); limited || ctx.Err() != nil {
				return nil, warns, err
			}
			warns = append(warns, fmt.Sprintf("tag %s: data del commit non letta, saltato", t.Name))
			continue
		}
		found = append(found, ghapi.Release{TagName: t.Name, Name: t.Name, TargetCommitish: t.Commit.SHA, CreatedAt: at,
			HTMLURL: strings.TrimSuffix(r.HTMLURL, "/") + "/releases/tag/" + t.Name})
		next[key] = t.Commit.SHA
	}
	sort.SliceStable(found, func(i, j int) bool { return found[i].CreatedAt.Before(found[j].CreatedAt) }) // dalla più vecchia
	out := make([]profile.ReleaseOutput, 0, len(found))
	for _, rel := range found {
		o, _, err := s.readRelease(ctx, cl, def, svc, r.FullName, rel, env)
		if err != nil {
			return nil, warns, err
		}
		warns = append(warns, o.Warnings...)
		out = append(out, o)
	}
	return out, warns, nil
}

func checkInputs(runs []ghapi.CheckRun) []profile.CheckRunInput {
	out := make([]profile.CheckRunInput, 0, len(runs))
	for _, x := range runs {
		ci := profile.CheckRunInput{ID: strconv.FormatInt(x.ID, 10), Name: x.Name, Status: x.Status, Conclusion: x.Conclusion,
			URL: x.HTMLURL, Summary: x.Output.Title}
		if x.CompletedAt != nil {
			ci.CompletedAt = x.CompletedAt.UTC()
		}
		out = append(out, ci)
	}
	return out
}

// repoPass è lo stato condiviso dai passi con cui si legge un repository: ciò che si è già
// raccolto (objs, warns) e i cursori da far avanzare (next).
type repoPass struct {
	cl   *ghapi.Client
	in   *syncInput
	r    repoRow
	sc   Scope
	svc  contract.Service
	cur  repoCursors
	next *repoCursors
	objs *repoObjects
	// warns sono gli avvisi raccolti finora, anche se un passo successivo fallisce.
	warns []string
}

// newRepoPass prepara i cursori di partenza: le copie delle mappe evitano di alterare quelli letti.
func newRepoPass(cl *ghapi.Client, in *syncInput, r repoRow, sc Scope) *repoPass {
	var cur repoCursors
	_ = json.Unmarshal(r.cursors, &cur)
	next := repoCursors{Releases: map[string]string{}, Deployments: map[string]string{}, ChecksSHA: cur.ChecksSHA, Commits: cur.Commits, Updates: cur.Updates,
		RenovateSHA: cur.RenovateSHA, Workflows: cur.Workflows, Branches: cur.Branches, PullChecks: cur.PullChecks, HeadSHA: cur.HeadSHA, HeadAt: cur.HeadAt}
	for k, v := range cur.Releases {
		next.Releases[k] = v
	}
	for k, v := range cur.Deployments {
		next.Deployments[k] = v
	}
	return &repoPass{cl: cl, in: in, r: r, sc: sc, svc: r.service(), cur: cur, next: &next, objs: &repoObjects{}}
}

// syncRepo legge da GitHub ciò che è cambiato in un repository (nessuna scrittura).
func (s *Service) syncRepo(ctx context.Context, cl *ghapi.Client, in *syncInput, r repoRow, sc Scope) (repoObjects, repoCursors, []string, error) {
	p := newRepoPass(cl, in, r, sc)
	if !r.syncEnabled() {
		return repoObjects{}, p.cur, nil, nil
	}
	fail := func(err error) (repoObjects, repoCursors, []string, error) {
		return *p.objs, p.cur, p.warns, err
	}
	// Gli allegati di sicurezza di una Release tecnica restano consultabili anche senza registrare la versione.
	if sc.Releases && (r.Role.Versions() || len(in.def.AssetNames()) > 0) {
		if err := s.stepReleases(ctx, p); err != nil {
			return fail(err)
		}
	}
	if sc.Deployments && r.Role.Application() && in.def.DeploymentsEnabled() {
		if err := s.stepDeployments(ctx, p); err != nil {
			return fail(err)
		}
	}
	head := ""
	if sc.Checks {
		var err error
		if head, err = s.stepChecks(ctx, p); err != nil {
			return fail(err)
		}
	}
	if sc.Commits {
		if err := s.stepCommitsAndPulls(ctx, p, head); err != nil {
			return fail(err)
		}
	}
	if sc.Checks && r.DefaultBranch != "" {
		ws, err := s.stepWorkflows(ctx, cl, r, p.svc, p.cur, p.next, p.objs, sc.Full)
		p.warns = append(p.warns, ws...)
		if err != nil {
			return fail(err)
		}
	}
	return *p.objs, *p.next, p.warns, nil
}

// stepReleases legge le Release nuove o cambiate (e i tag senza Release) e avanza i loro cursori.
func (s *Service) stepReleases(ctx context.Context, p *repoPass) error {
	r, def, sc, cl := p.r, p.in.def, p.sc, p.cl
	var todo []ghapi.Release
	seenRun := 0
	withRelease := map[string]bool{} // tag che hanno una Release, anche in bozza
	err := cl.Releases(ctx, r.FullName, 5, func(rel ghapi.Release) (bool, error) {
		withRelease[rel.TagName] = true
		if rel.Draft || !def.AcceptsRepoTag(r.FullName, rel.TagName, rel.Prerelease) {
			return false, nil
		}
		id := strconv.FormatInt(rel.ID, 10)
		if !sc.Full && p.cur.Releases[id] == releaseFingerprint(rel, def) {
			seenRun++
			return seenRun >= 10, nil // dieci già lette di fila: il resto è storia nota
		}
		seenRun = 0
		todo = append(todo, rel)
		return len(todo) >= maxReleasesPerSync, nil
	})
	if err != nil {
		return fmt.Errorf("Release: %w", err)
	}
	for i := len(todo) - 1; i >= 0; i-- { // dalla più vecchia: l'ordine dei rilasci conta
		rel := todo[i]
		out, complete, err := s.readRelease(ctx, cl, def, p.svc, r.FullName, rel, p.in.env)
		if err != nil {
			return err
		}
		p.warns = append(p.warns, out.Warnings...)
		p.objs.releases = append(p.objs.releases, out)
		if complete {
			p.next.Releases[strconv.FormatInt(rel.ID, 10)] = releaseFingerprint(rel, def)
		}
	}
	if r.Role.Versions() && def.ReadsBareTags(r.FullName) {
		bare, w, err := s.bareTags(ctx, cl, def, p.svc, r, p.in.env, sc.Full, withRelease, p.cur.Releases, p.next.Releases)
		if err != nil {
			return err
		}
		p.warns = append(p.warns, w...)
		p.objs.releases = append(p.objs.releases, bare...)
	}
	trimReleaseCursors(p.next.Releases)
	return nil
}

// trimReleaseCursors tiene limitato il cursore delle Release: non cresce senza limite.
func trimReleaseCursors(m map[string]string) {
	if len(m) > 300 {
		for k := range m {
			if len(m) <= 200 {
				break
			}
			delete(m, k)
		}
	}
}

// stepDeployments legge i deployment cambiati e toglie dal cursore quelli non più elencati.
func (s *Service) stepDeployments(ctx context.Context, p *repoPass) error {
	r, def, sc, cl := p.r, p.in.def, p.sc, p.cl
	deps, err := cl.Deployments(ctx, r.FullName, def.DeploymentsMax())
	if err != nil {
		return fmt.Errorf("Deployments: %w", err)
	}
	listed := map[string]bool{}
	for i := len(deps) - 1; i >= 0; i-- {
		d := deps[i]
		id := strconv.FormatInt(d.ID, 10)
		listed[id] = true
		if pagesDeployment(def, d.Environment) {
			continue
		}
		prev := p.cur.Deployments[id]
		if !sc.Full && terminalMark(prev) {
			continue
		}
		stt, err := cl.LatestDeploymentStatus(ctx, r.FullName, d.ID)
		if err != nil {
			return fmt.Errorf("stato del deployment %d: %w", d.ID, err)
		}
		state, at, mark := "pending", d.CreatedAt, "0:pending"
		if stt != nil {
			state, at, mark = stt.State, stt.CreatedAt, strconv.FormatInt(stt.ID, 10)+":"+stt.State
		}
		if !sc.Full && prev == mark {
			continue
		}
		version, digest := def.DeploymentVersion(d.Raw)
		if version == "" && len(d.SHA) >= 12 {
			version = d.SHA[:12]
		}
		p.objs.deployments = append(p.objs.deployments, contract.Deployment{
			Service: p.svc, Environment: def.DeploymentEnv(d.Environment), Version: version, Digest: digest,
			Status: profile.DeploymentStatus(state), At: at.UTC(), Source: "pipeline", ExternalRef: "github:deployment:" + id,
		})
		p.next.Deployments[id] = mark
	}
	for k := range p.next.Deployments {
		if !listed[k] {
			delete(p.next.Deployments, k)
		}
	}
	return nil
}

// stepChecks legge i check run della testa del ramo principale e ne restituisce lo sha.
func (s *Service) stepChecks(ctx context.Context, p *repoPass) (string, error) {
	r, cl := p.r, p.cl
	sha, err := cl.BranchHead(ctx, r.FullName, r.DefaultBranch)
	if err != nil {
		return "", fmt.Errorf("branch %s: %w", r.DefaultBranch, err)
	}
	if !p.sc.Full && sha == p.cur.ChecksSHA {
		return sha, nil
	}
	runs, via, err := cl.ChecksWithFallback(ctx, r.FullName, sha)
	if err != nil {
		return sha, fmt.Errorf("check run: %w", err)
	}
	if via != "checks" {
		// Token fine-grained: niente permesso «Checks», si leggono Actions o stati del commit.
		p.warns = append(p.warns, fmt.Sprintf("check run non leggibili con questo token (403): controlli letti da %s", map[string]string{"actions": "GitHub Actions", "statuses": "stati del commit"}[via]))
	}
	cr, ready := p.in.def.BuildCheckRun(p.svc, sha, r.DefaultBranch, checkInputs(runs), p.in.verdict)
	if ready {
		if cr.At.IsZero() {
			cr.At = s.o.Now().UTC()
		}
		p.objs.checkRun = &cr
		p.next.ChecksSHA = sha
	}
	return sha, nil
}

// stepCommitsAndPulls legge commit e pull request aperte: sono un di più, quindi un errore
// diverso da limite di velocità o interruzione diventa un avviso.
func (s *Service) stepCommitsAndPulls(ctx context.Context, p *repoPass, head string) error {
	res, err := s.readCommits(ctx, p.cl, p.r, p.svc, p.cur.Commits, p.sc.Full)
	if err != nil {
		// I commit sono un di più: un errore (repository vuoto, ecc.) non ferma release e controlli;
		// il cursore dei commit non avanza e la volta dopo si riprova.
		if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
			return err
		}
		p.warns = append(p.warns, err.Error())
	} else {
		p.objs.commits = res.Commits
		p.objs.commitLog = res.Log
		p.next.Commits = res.Next
		p.warns = append(p.warns, res.Warnings...)
	}
	pulls, pullsOK, err := s.stepOpenPulls(ctx, p)
	if err != nil {
		return err
	}
	head, err = s.stepRenovate(ctx, p, head, pulls, pullsOK)
	if err != nil {
		return err
	}
	if pullsOK {
		return s.stepBranches(ctx, p, head, pulls)
	}
	return nil
}

// stepOpenPulls legge le pull request aperte e consegna gli aggiornamenti dei robot delle dipendenze.
// pullsOK è falso se l'elenco manca o è troncato (un errore diverso da limite o interruzione è un avviso).
func (s *Service) stepOpenPulls(ctx context.Context, p *repoPass) ([]ghapi.OpenPull, bool, error) {
	pulls, truncated, err := p.cl.OpenPulls(ctx, p.r.FullName, 0)
	switch {
	case err != nil:
		if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
			return nil, false, err
		}
		p.warns = append(p.warns, "pull request aperte: "+err.Error())
	// Con l'elenco troncato non si consegna: l'elenco di un motore è completo e chiuderebbe
	// per errore gli aggiornamenti oltre la soglia.
	case truncated:
		p.warns = append(p.warns, fmt.Sprintf("più di %d pull request aperte: gli aggiornamenti delle dipendenze non si leggono, perché l'elenco non sarebbe completo", ghapi.MaxOpenPulls))
	default:
		batches, fp := BuildDependencyUpdates(p.svc, pulls, p.in.it.Config.UpdateAuthors)
		for _, b := range batches {
			if p.sc.Full || fp[b.Engine] != p.cur.Updates[b.Engine] {
				p.objs.updates = append(p.objs.updates, b)
			}
		}
		p.next.Updates = fp
	}
	return pulls, err == nil && !truncated, nil
}

// stepRenovate rilegge il file di Renovate quando cambia il ramo principale e restituisce la testa del ramo.
func (s *Service) stepRenovate(ctx context.Context, p *repoPass, head string, pulls []ghapi.OpenPull, pullsOK bool) (string, error) {
	r := p.r
	rn := &contract.RenovateConfigRead{Service: p.svc, At: s.o.Now().UTC()}
	if pullsOK {
		rn.OpenPulls = make([]int, 0, len(pulls))
		for _, pl := range pulls {
			rn.OpenPulls = append(rn.OpenPulls, pl.Number)
		}
	}
	// Il file di Renovate si rilegge quando cambia il ramo principale (una pull request unita,
	// la proposta di Regia compresa); un errore è un avviso e la volta dopo si riprova.
	if head == "" {
		var err error
		if head, err = p.cl.BranchHead(ctx, r.FullName, r.DefaultBranch); err != nil {
			if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return head, err
			}
			p.warns = append(p.warns, "file di Renovate non riletto: "+err.Error())
			head = ""
		}
	}
	if head != "" && (p.sc.Full || head != p.cur.RenovateSHA) {
		f, err := readRenovateFile(ctx, p.cl, r.FullName, r.DefaultBranch)
		switch {
		case err != nil:
			if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return head, err
			}
			p.warns = append(p.warns, "file di Renovate non riletto: "+err.Error())
		default:
			rn.File = f
			p.next.RenovateSHA = head
		}
	}
	if rn.File != nil || rn.OpenPulls != nil {
		p.objs.renovate = rn
	}
	return head, nil
}

// stepBranches costruisce l'insieme dei rami e i controlli delle pull request aperte.
func (s *Service) stepBranches(ctx context.Context, p *repoPass, head string, pulls []ghapi.OpenPull) error {
	r, cl, next := p.r, p.cl, p.next
	var err error
	if head != "" && head != p.cur.HeadSHA {
		if next.HeadAt, err = cl.CommitTime(ctx, r.FullName, head); err != nil || next.HeadAt.IsZero() {
			if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return err
			}
			next.HeadAt = s.o.Now().UTC()
		}
		next.HeadSHA = head
	}
	set, fp := BuildBranches(p.svc, r.DefaultBranch, next.HeadSHA, next.HeadAt, pulls, p.in.it.Config.UpdateAuthors)
	if p.sc.Full || fp != p.cur.Branches {
		p.objs.branches, next.Branches = &set, fp
	}
	done := p.cur.PullChecks
	if p.sc.Full {
		done = nil
	}
	p.objs.pullChecks, next.PullChecks, err = PullChecks(ctx, p.svc, p.in.def, p.in.verdict, pulls, done, s.o.Now().UTC(), func(ctx context.Context, sha string) ([]profile.CheckRunInput, error) {
		runs, _, err := cl.ChecksWithFallback(ctx, r.FullName, sha)
		return checkInputs(runs), err
	})
	if err != nil {
		if _, ok := ghapi.IsRateLimited(err); ok || ctx.Err() != nil {
			return err
		}
		p.warns = append(p.warns, "controlli delle pull request: "+err.Error())
	}
	return nil
}

// pagesDeployment: i deployment di GitHub Pages pubblicano il sito del repository e non sono un
// ambiente dell'applicazione; si leggono solo se il profilo mappa l'ambiente esplicitamente.
func pagesDeployment(def *profile.Definition, env string) bool {
	return strings.EqualFold(env, "github-pages") && def.DeploymentEnv(env) == env
}

func terminalMark(m string) bool {
	_, state, ok := strings.Cut(m, ":")
	return ok && (state == "success" || state == "failure" || state == "error" || state == "inactive")
}

// ingestRepo consegna gli oggetti di un repository e ne salva i cursori, insieme.
// ingestRepo restituisce quanti collegamenti commit → elemento nuovi ha creato.
func (s *Service) ingestRepo(ctx context.Context, c *claim, r repoRow, objs repoObjects, cur repoCursors) (int, error) {
	linked := 0
	curJSON, _ := json.Marshal(cur)
	ing := s.o.Ingestor
	act := systemActor(c.actor)
	err := s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		linked = 0
		if err := r.lockBinding(ctx, tx); err != nil {
			return err
		}
		if si, ok := ing.(contract.ServiceIngestor); ok {
			if err := si.IngestService(ctx, tx, act, r.service()); err != nil {
				return err
			}
		}
		if err := ingestReleaseObjects(ctx, tx, ing, act, r, objs.releases); err != nil {
			return err
		}
		for _, d := range objs.deployments {
			if err := ing.IngestDeployment(ctx, tx, act, d); err != nil {
				return err
			}
		}
		if objs.checkRun != nil {
			if err := ing.IngestCheckRun(ctx, tx, act, *objs.checkRun); err != nil {
				return err
			}
		}
		if ci, ok := ing.(contract.CommitIngestor); ok && len(objs.commits) > 0 {
			n, err := ci.IngestCommits(ctx, tx, act, r.service(), objs.commits)
			if err != nil {
				return err
			}
			linked = n
		}
		if err := ingestCommitLog(ctx, tx, ing, act, r.service(), objs.commitLog); err != nil {
			return err
		}
		if err := ingestWorkflows(ctx, tx, ing, act, objs.workflows); err != nil {
			return err
		}
		if err := ingestDependencyObjects(ctx, tx, ing, act, objs); err != nil {
			return err
		}
		q := githubsql.New(tx)
		if err := q.SaveRepositoryCursors(ctx, githubsql.SaveRepositoryCursorsParams{ID: r.ID, Cursors: curJSON}); err != nil {
			return err
		}
		// La sincronizzazione è viva: il lease si allunga.
		return q.ExtendSyncLease(ctx, githubsql.ExtendSyncLeaseParams{IntegrationID: c.integrationID, LeaseMinutes: leaseMinutes})
	})
	return linked, err
}

// ingestReleaseObjects consegna rilasci, SBOM e rapporti di vulnerabilità nell'ordine di lettura.
func ingestReleaseObjects(ctx context.Context, tx pgx.Tx, ing contract.Ingestor, act engine.Actor, r repoRow, releases []profile.ReleaseOutput) error {
	for _, ro := range releases {
		if r.Role.Versions() {
			r.separateVersion(&ro.Release)
			if err := ing.IngestRelease(ctx, tx, act, ro.Release); err != nil {
				return err
			}
		}
		if ro.SBOM != nil {
			if err := ing.IngestSBOM(ctx, tx, act, *ro.SBOM); err != nil {
				return err
			}
		}
		if ro.Vulns != nil {
			if err := ing.IngestVulnReport(ctx, tx, act, *ro.Vulns); err != nil {
				return err
			}
		}
	}
	return nil
}

// ingestDependencyObjects consegna rami, controlli delle pull request, aggiornamenti delle dipendenze e file di Renovate.
func ingestDependencyObjects(ctx context.Context, tx pgx.Tx, ing contract.Ingestor, act engine.Actor, objs repoObjects) error {
	if bi, ok := ing.(contract.BranchIngestor); ok && objs.branches != nil {
		if err := bi.IngestBranches(ctx, tx, act, *objs.branches); err != nil {
			return err
		}
	}
	for _, c := range objs.pullChecks {
		if err := ing.IngestCheckRun(ctx, tx, act, c); err != nil {
			return err
		}
	}
	if di, ok := ing.(contract.DependencyUpdateIngestor); ok {
		for _, u := range objs.updates {
			if err := di.IngestDependencyUpdates(ctx, tx, act, u); err != nil {
				return err
			}
		}
	}
	if ri, ok := ing.(contract.RenovateConfigIngestor); ok && objs.renovate != nil {
		if err := ri.IngestRenovateConfig(ctx, tx, act, *objs.renovate); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ingestGitOps(ctx context.Context, c *claim, deps []contract.Deployment) error {
	if len(deps) == 0 {
		return nil
	}
	act := systemActor(c.actor)
	return s.o.DB.InTenant(ctx, c.tenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		for _, d := range deps {
			if err := s.o.Ingestor.IngestDeployment(ctx, tx, act, d); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------------------------------------------------------------------
// Repository GitOps
// ---------------------------------------------------------------------

// serviceIndex associa i servizi letti dai file degli ambienti ai repository confermati.
type serviceIndex map[string]contract.Service

func newServiceIndex(repos []repoRow) serviceIndex {
	idx := serviceIndex{}
	for _, r := range repos {
		if !r.Role.Application() {
			continue
		}
		svc := r.service()
		for _, k := range []string{strings.ToLower(r.Name), strings.ToLower(r.ServiceName)} {
			if _, ok := idx[k]; !ok || k == strings.ToLower(r.ServiceName) {
				idx[k] = svc
			}
		}
	}
	return idx
}

func (idx serviceIndex) fingerprint() string {
	keys := make([]string, 0, len(idx))
	for k, v := range idx {
		keys = append(keys, k+"="+v.Name+"/"+v.Application)
	}
	slices.Sort(keys)
	h := sha256.Sum256([]byte(strings.Join(keys, ",")))
	return hex.EncodeToString(h[:8])
}

func (idx serviceIndex) match(es profile.EnvService) (contract.Service, bool) {
	for _, k := range []string{es.Name, es.Key, profile.ImageName(es.Image)} {
		if svc, ok := idx[strings.ToLower(strings.TrimSpace(k))]; ok && k != "" {
			return svc, true
		}
	}
	return contract.Service{}, false
}

// gitopsPass è lo stato condiviso dai passi con cui si legge un repository GitOps.
type gitopsPass struct {
	cl   *ghapi.Client
	spec *profile.GitOpsSpec
	repo string
	head string
	idx  serviceIndex
	full bool
	cur  gitopsCursor
	next *gitopsCursor
}

// gitopsBranch sceglie il ramo da leggere: quello del profilo, poi quello già noto, poi il principale.
func gitopsBranch(ctx context.Context, cl *ghapi.Client, spec *profile.GitOpsSpec, repo string, cur gitopsCursor) (string, error) {
	branch := spec.Branch
	if branch == "" {
		branch = cur.Branch
	}
	if branch == "" {
		rp, err := cl.Repo(ctx, repo)
		if err != nil {
			return "", err
		}
		branch = rp.DefaultBranch
	}
	return branch, nil
}

// gitopsEnvironments elenca gli ambienti: quelli del profilo o le cartelle sotto il percorso base.
func gitopsEnvironments(ctx context.Context, cl *ghapi.Client, spec *profile.GitOpsSpec, repo, head string) ([]string, error) {
	envs := spec.Environments
	if len(envs) > 0 {
		return envs, nil
	}
	base, ok := spec.EnvBase()
	if !ok {
		return nil, errors.New("il percorso degli ambienti non finisce con {environment}: elenca gli ambienti nel profilo")
	}
	entries, err := cl.Dir(ctx, repo, base, head)
	if err != nil {
		return nil, fmt.Errorf("cartella %s: %w", base, err)
	}
	for _, e := range entries {
		if e.Type == "dir" {
			envs = append(envs, e.Name)
		}
	}
	return envs, nil
}

// gitopsFileDeployments traduce un file di ambiente nei deployment dei servizi che contiene.
func (s *Service) gitopsFileDeployments(ctx context.Context, p *gitopsPass, env string, e ghapi.Content) ([]contract.Deployment, []string, error) {
	var warns []string
	raw, _, err := p.cl.File(ctx, p.repo, e.Path, p.head)
	if err != nil {
		return nil, warns, fmt.Errorf("file %s: %w", e.Path, err)
	}
	services, err := p.spec.ParseEnvFile(e.Name, raw)
	if err != nil {
		return nil, []string{err.Error()}, nil
	}
	commit, at, err := p.cl.LastCommitTime(ctx, p.repo, e.Path, p.head)
	if err != nil {
		return nil, warns, err
	}
	if at.IsZero() {
		at, commit = s.o.Now().UTC(), p.head
	}
	if len(commit) > 12 {
		commit = commit[:12]
	}
	var out []contract.Deployment
	for _, es := range services {
		svc, ok := p.idx.match(es)
		if !ok {
			warns = append(warns, fmt.Sprintf("servizio %s in %s senza repository associato", es.Key, env))
			continue
		}
		out = append(out, contract.Deployment{Service: svc, Environment: p.spec.EnvName(env), Version: es.Version, Digest: es.Digest,
			Status: "running", At: at, Source: "gitops", ExternalRef: p.repo + "@" + commit + ":" + e.Path})
	}
	return out, warns, nil
}

// gitopsEnvDeployments legge i file cambiati di una cartella ambiente e aggiorna i cursori dei file.
func (s *Service) gitopsEnvDeployments(ctx context.Context, p *gitopsPass, env string, entries []ghapi.Content) ([]contract.Deployment, []string, error) {
	var warns []string
	var out []contract.Deployment
	for _, e := range entries {
		if e.Type != "file" || !p.spec.MatchFile(e.Name) {
			continue
		}
		p.next.Files[e.Path] = e.SHA
		if !p.full && p.cur.Files[e.Path] == e.SHA {
			continue
		}
		deps, w, err := s.gitopsFileDeployments(ctx, p, env, e)
		warns = append(warns, w...)
		if err != nil {
			return nil, warns, err
		}
		out = append(out, deps...)
	}
	return out, warns, nil
}

// syncGitOps legge lo stato degli ambienti di un repository GitOps.
func (s *Service) syncGitOps(ctx context.Context, cl *ghapi.Client, spec *profile.GitOpsSpec, repo string, cur gitopsCursor, full bool, idx serviceIndex) ([]contract.Deployment, gitopsCursor, []string, error) {
	var warns []string
	branch, err := gitopsBranch(ctx, cl, spec, repo, cur)
	if err != nil {
		return nil, cur, warns, err
	}
	head, err := cl.BranchHead(ctx, repo, branch)
	if err != nil {
		return nil, cur, warns, err
	}
	if cur.Index != idx.fingerprint() {
		full = true
	}
	if !full && head == cur.Head && branch == cur.Branch {
		return nil, cur, warns, nil
	}
	envs, err := gitopsEnvironments(ctx, cl, spec, repo, head)
	if err != nil {
		return nil, cur, warns, err
	}
	next := gitopsCursor{Branch: branch, Head: head, Files: map[string]string{}, Index: idx.fingerprint()}
	p := &gitopsPass{cl: cl, spec: spec, repo: repo, head: head, idx: idx, full: full, cur: cur, next: &next}
	var out []contract.Deployment
	for _, env := range envs {
		dir := spec.EnvPath(env)
		entries, err := cl.Dir(ctx, repo, dir, head)
		if ghapi.IsNotFound(err) {
			warns = append(warns, "cartella "+dir+" assente")
			continue
		}
		if err != nil {
			return nil, cur, warns, fmt.Errorf("cartella %s: %w", dir, err)
		}
		deps, w, err := s.gitopsEnvDeployments(ctx, p, env, entries)
		warns = append(warns, w...)
		if err != nil {
			return nil, cur, warns, err
		}
		out = append(out, deps...)
	}
	return out, next, warns, nil
}
