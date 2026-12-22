package github

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/commitsync"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/platform/clip"
	"regia/internal/platform/db"
)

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
