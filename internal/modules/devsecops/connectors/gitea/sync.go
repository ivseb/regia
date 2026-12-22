package gitea

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/commitsync"
	"regia/internal/modules/devsecops/connectors/gitea/giteaapi"
	"regia/internal/modules/devsecops/connectors/gitea/internal/giteasql"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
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

func (s *Service) execute(ctx context.Context, c *claim) {
	start := s.o.Now()
	st := Stats{}
	status := "ok"
	var errMsg string
	var rate *ghapi.RateLimit
	var rateReset time.Time
	sc := c.scope.normalized()

	func() {
		in, err := s.loadInput(ctx, c.tenantID, c.integrationID, sc.RepoIDs)
		if err != nil {
			status, errMsg = "error", err.Error()
			return
		}
		st.ProfileVersion = in.version
		cl, err := s.client(in.it.Config, in.sec)
		if err != nil {
			status, errMsg = "error", "configurazione: "+err.Error()
			return
		}
		defer func() {
			r := cl.Rate()
			if r.Limit > 0 {
				rate = &r
			}
			st.Requests = cl.Requests()
		}()
		stop := func(err error) bool {
			if reset, ok := giteaapi.IsRateLimited(err); ok {
				status, errMsg, rateReset = "rate_limited", err.Error(), reset
				return true
			}
			if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
				status, errMsg = "error", "sincronizzazione interrotta: "+err.Error()
				return true
			}
			return false
		}
		if sc.Discover {
			res, err := s.discover(ctx, c.tenantID, in.it, cl)
			if err != nil {
				if stop(err) {
					return
				}
				st.fail("scoperta dei repository: " + err.Error())
			} else {
				st.Discovered, st.NewRepos = res.Found, res.New
				if in2, err := s.loadInput(ctx, c.tenantID, c.integrationID, sc.RepoIDs); err == nil {
					in.repos = in2.repos // i repository scomparsi non si sincronizzano più
				}
			}
		}
		for _, r := range in.repos {
			if ctx.Err() != nil {
				stop(ctx.Err())
				return
			}
			st.Repos++
			objs, cur, err := s.syncRepo(ctx, cl, in, r, sc)
			for _, w := range objs.warnings {
				st.warn(r.FullName + ": " + w)
			}
			if err != nil {
				s.repoError(ctx, c.tenantID, r.ID, err)
				if stop(err) {
					return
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
		}
	}()

	// Prima sincronizzazione riuscita: le metriche DORA si calcolano subito (poi ogni ora).
	if status == "ok" || status == "partial" {
		if err := commitsync.RecomputeFirst(context.WithoutCancel(ctx), s.o.DB, c.tenantID, s.o.Ingestor); err != nil {
			st.warn("metriche DORA non ricalcolate: " + err.Error())
		}
	}
	if status == "ok" && len(st.Errors) > 0 {
		status = "partial"
		errMsg = st.Errors[0]
	}
	st.DurationMS = s.o.Now().Sub(start).Milliseconds()
	s.finish(context.WithoutCancel(ctx), c, st, status, errMsg, rate, rateReset)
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

// ---------------------------------------------------------------------
// Un repository
// ---------------------------------------------------------------------

type repoObjects struct {
	releases  []profile.ReleaseOutput
	checkRun  *contract.CheckRun
	commits   []contract.Commit
	commitLog []contract.Commit // registro di tutti i commit letti
	// updates: gli aggiornamenti delle dipendenze da consegnare, un elenco per ogni motore cambiato.
	updates []contract.DependencyUpdates
	// renovate: il file di Renovate riletto e le pull request aperte (nil: niente da consegnare).
	renovate *contract.RenovateConfigRead
	// branches: il ramo principale e le pull request aperte, se cambiati; pullChecks: i loro controlli.
	branches    *contract.BranchSet
	pullChecks  []contract.CheckRun
	warnings    []string
	attachments int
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

// releaseFingerprint cambia quando cambia la release o i suoi allegati (un allegato aggiunto
// dopo la pubblicazione): la release si rilegge.
func releaseFingerprint(r giteaapi.Release) string {
	var b strings.Builder
	b.WriteString(r.TagName)
	fmt.Fprintf(&b, "@%d#%d", r.At().Unix(), r.ID)
	var ls []string
	for _, l := range r.Assets {
		ls = append(ls, fmt.Sprintf("%s=%d", l.Name, l.Size))
	}
	slices.Sort(ls)
	for _, l := range ls {
		b.WriteString("|" + l)
	}
	return b.String()
}

// readRelease traduce una release con i suoi allegati. complete è falso se un allegato
// presente non si è scaricato: la release si riproverà.
func (s *Service) readRelease(ctx context.Context, cl *giteaapi.Client, def *profile.Definition, svc contract.Service, repo string,
	rel giteaapi.Release, env string) (profile.ReleaseOutput, resolved, bool, error) {
	res, err := s.resolveAssets(ctx, cl, rel, def)
	if err != nil {
		return profile.ReleaseOutput{}, res, false, err
	}
	in := profile.ReleaseInput{Service: svc, Tag: rel.TagName, Name: rel.Name, Author: rel.Author.Login, URL: rel.HTMLURL,
		PublishedAt: rel.At(), Assets: res.Assets, Present: res.Present}
	if sha, err := cl.TagCommit(ctx, repo, rel.TagName); err == nil && isSHA(sha) {
		in.Commit = sha
	} else if err != nil {
		if _, ok := giteaapi.IsRateLimited(err); ok || ctx.Err() != nil {
			return profile.ReleaseOutput{}, res, false, err
		}
	}
	out := def.ExtractRelease(in, env)
	out.Warnings = append(append([]string{}, res.Warnings...), out.Warnings...)
	return out, res, !res.Incomplete, nil
}

// statusInputs traduce gli stati di un commit nei check run del profilo.
func statusInputs(sts []giteaapi.Status) []profile.CheckRunInput {
	out := make([]profile.CheckRunInput, 0, len(sts))
	for _, st := range sts {
		ci := profile.CheckRunInput{ID: strconv.FormatInt(st.ID, 10), Name: st.Context, URL: st.TargetURL, Summary: clip.Runes(st.Description, 300)}
		switch st.State {
		case "success":
			ci.Status, ci.Conclusion = "completed", "success"
		case "failure", "error":
			ci.Status, ci.Conclusion = "completed", "failure"
		case "warning":
			ci.Status, ci.Conclusion = "completed", "neutral"
		default: // pending
			ci.Status = "in_progress"
		}
		if ci.Status == "completed" {
			ci.CompletedAt = st.UpdatedAt.UTC()
			if ci.CompletedAt.IsZero() {
				ci.CompletedAt = st.CreatedAt.UTC()
			}
		}
		out = append(out, ci)
	}
	return out
}

// syncRepo legge da Gitea ciò che è cambiato in un repository (nessuna scrittura).
func (s *Service) syncRepo(ctx context.Context, cl *giteaapi.Client, in *syncInput, r repoRow, sc Scope) (repoObjects, repoCursors, error) {
	var objs repoObjects
	var cur repoCursors
	_ = json.Unmarshal(r.cursors, &cur)
	next := repoCursors{Releases: map[string]string{}, ChecksMark: cur.ChecksMark, Commits: cur.Commits, Updates: cur.Updates,
		RenovateSHA: cur.RenovateSHA, Branches: cur.Branches, PullChecks: cur.PullChecks, HeadSHA: cur.HeadSHA, HeadAt: cur.HeadAt}
	for k, v := range cur.Releases {
		next.Releases[k] = v
	}
	svc := serviceOf(r.Repo)
	def := in.def

	if sc.Releases {
		var todo []giteaapi.Release
		seenRun := 0
		err := cl.Releases(ctx, r.FullName, 5, func(rel giteaapi.Release) (bool, error) {
			if rel.Draft || !def.AcceptsRepoTag(r.FullName, rel.TagName, rel.Prerelease) {
				return false, nil
			}
			if !sc.Full && cur.Releases[rel.TagName] == releaseFingerprint(rel) {
				seenRun++
				return seenRun >= 10, nil // dieci già lette di fila: il resto è storia nota
			}
			seenRun = 0
			todo = append(todo, rel)
			return len(todo) >= maxReleasesPerSync, nil
		})
		if err != nil {
			return objs, cur, fmt.Errorf("release: %w", err)
		}
		for i := len(todo) - 1; i >= 0; i-- { // dalla più vecchia: l'ordine dei rilasci conta
			rel := todo[i]
			out, res, complete, err := s.readRelease(ctx, cl, def, svc, r.FullName, rel, in.env)
			if err != nil {
				return objs, cur, err
			}
			objs.warnings = append(objs.warnings, out.Warnings...)
			objs.attachments += res.Downloaded
			objs.releases = append(objs.releases, out)
			if complete {
				next.Releases[rel.TagName] = releaseFingerprint(rel)
			}
		}
		if len(next.Releases) > 300 { // i cursori non crescono senza limite
			for k := range next.Releases {
				if len(next.Releases) <= 200 {
					break
				}
				delete(next.Releases, k)
			}
		}
	}

	head := ""
	if sc.Checks && r.DefaultBranch != "" {
		cs, err := cl.CombinedStatus(ctx, r.FullName, r.DefaultBranch)
		if err != nil {
			return objs, cur, fmt.Errorf("stati del branch %s: %w", r.DefaultBranch, err)
		}
		head = cs.SHA
		if cs.SHA != "" && len(cs.Statuses) > 0 {
			runs := statusInputs(cs.Statuses)
			cr, ready := def.BuildCheckRun(svc, cs.SHA, r.DefaultBranch, runs, in.verdict)
			mark := cs.SHA + ":" + cs.State
			if ready && (sc.Full || mark != cur.ChecksMark) {
				if cr.RunID == "" {
					cr.RunID = cs.SHA[:min(len(cs.SHA), 12)]
				}
				if cr.At.IsZero() {
					cr.At = s.o.Now().UTC()
				}
				objs.checkRun = &cr
				next.ChecksMark = mark
			}
		}
	}

	if sc.Commits && r.DefaultBranch != "" {
		res, err := commitsync.Read(ctx, commitSource{cl: cl, repo: r.FullName, branch: r.DefaultBranch}, svc, cur.Commits, sc.Full, s.o.Now())
		if err != nil {
			// I commit sono un di più: un errore (repository vuoto, Gitea vecchio senza `since`) non ferma
			// release e controlli; il cursore dei commit non avanza e la volta dopo si riprova.
			if _, ok := giteaapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return objs, cur, err
			}
			objs.warnings = append(objs.warnings, err.Error())
		} else {
			objs.commits = res.Commits
			objs.commitLog = res.Log
			next.Commits = res.Next
			objs.warnings = append(objs.warnings, res.Warnings...)
		}
	}
	if sc.Commits {
		// Le pull request aperte dei robot delle dipendenze (renovate[bot], dependabot[bot] e gli
		// autori in più, di solito l'utente del Renovate self-hosted). Un errore è un avviso e
		// l'impronta non avanza.
		pulls, truncated, err := cl.OpenPulls(ctx, r.FullName, 0)
		switch {
		case err != nil:
			if _, ok := giteaapi.IsRateLimited(err); ok || ctx.Err() != nil {
				return objs, cur, err
			}
			objs.warnings = append(objs.warnings, "pull request aperte: "+err.Error())
		// Con l'elenco troncato non si consegna: l'elenco di un motore è completo e chiuderebbe
		// per errore gli aggiornamenti oltre la soglia.
		case truncated:
			objs.warnings = append(objs.warnings, fmt.Sprintf("più di %d pull request aperte: gli aggiornamenti delle dipendenze non si leggono, perché l'elenco non sarebbe completo", ghapi.MaxOpenPulls))
		default:
			batches, fp := ghconn.BuildDependencyUpdates(svc, pulls, in.it.Config.UpdateAuthors)
			for _, b := range batches {
				if sc.Full || fp[b.Engine] != cur.Updates[b.Engine] {
					objs.updates = append(objs.updates, b)
				}
			}
			next.Updates = fp
		}
		rn := &contract.RenovateConfigRead{Service: svc, At: s.o.Now().UTC()}
		if err == nil && !truncated {
			rn.OpenPulls = make([]int, 0, len(pulls))
			for _, p := range pulls {
				rn.OpenPulls = append(rn.OpenPulls, p.Number)
			}
		}
		// Il file di Renovate si rilegge quando cambia il ramo principale (una pull request unita,
		// la proposta di Regia compresa); un errore è un avviso e la volta dopo si riprova.
		if head == "" && r.DefaultBranch != "" {
			cs, err := cl.CombinedStatus(ctx, r.FullName, r.DefaultBranch)
			switch {
			case err != nil:
				if _, ok := giteaapi.IsRateLimited(err); ok || ctx.Err() != nil {
					return objs, cur, err
				}
				objs.warnings = append(objs.warnings, "file di Renovate non riletto: "+err.Error())
			default:
				head = cs.SHA
			}
		}
		if head != "" && (sc.Full || head != cur.RenovateSHA) {
			f, err := readRenovateFile(ctx, cl, r.FullName, r.DefaultBranch)
			switch {
			case err != nil:
				if _, ok := giteaapi.IsRateLimited(err); ok || ctx.Err() != nil {
					return objs, cur, err
				}
				objs.warnings = append(objs.warnings, "file di Renovate non riletto: "+err.Error())
			default:
				rn.File = f
				next.RenovateSHA = head
			}
		}
		if rn.File != nil || rn.OpenPulls != nil {
			objs.renovate = rn
		}
		if rn.OpenPulls != nil {
			if head != "" && head != cur.HeadSHA {
				if next.HeadAt, err = cl.CommitTime(ctx, r.FullName, head); err != nil || next.HeadAt.IsZero() {
					if _, ok := giteaapi.IsRateLimited(err); ok || ctx.Err() != nil {
						return objs, cur, err
					}
					next.HeadAt = s.o.Now().UTC()
				}
				next.HeadSHA = head
			}
			set, fp := ghconn.BuildBranches(svc, r.DefaultBranch, next.HeadSHA, next.HeadAt, pulls, in.it.Config.UpdateAuthors)
			if sc.Full || fp != cur.Branches {
				objs.branches, next.Branches = &set, fp
			}
			done := cur.PullChecks
			if sc.Full {
				done = nil
			}
			objs.pullChecks, next.PullChecks, err = ghconn.PullChecks(ctx, svc, def, in.verdict, pulls, done, s.o.Now().UTC(), func(ctx context.Context, sha string) ([]profile.CheckRunInput, error) {
				cs, err := cl.CombinedStatus(ctx, r.FullName, sha)
				if err != nil {
					return nil, err
				}
				return statusInputs(cs.Statuses), nil
			})
			if err != nil {
				if _, ok := giteaapi.IsRateLimited(err); ok || ctx.Err() != nil {
					return objs, cur, err
				}
				objs.warnings = append(objs.warnings, "controlli delle pull request: "+err.Error())
			}
		}
	}
	return objs, next, nil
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
		if si, ok := ing.(contract.ServiceIngestor); ok {
			if err := si.IngestService(ctx, tx, act, serviceOf(r.Repo)); err != nil {
				return err
			}
		}
		for _, ro := range objs.releases {
			if err := ing.IngestRelease(ctx, tx, act, ro.Release); err != nil {
				return err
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
		if objs.checkRun != nil {
			if err := ing.IngestCheckRun(ctx, tx, act, *objs.checkRun); err != nil {
				return err
			}
		}
		if ci, ok := ing.(contract.CommitIngestor); ok && len(objs.commits) > 0 {
			n, err := ci.IngestCommits(ctx, tx, act, serviceOf(r.Repo), objs.commits)
			if err != nil {
				return err
			}
			linked = n
		}
		if err := ingestCommitLog(ctx, tx, ing, act, serviceOf(r.Repo), objs.commitLog); err != nil {
			return err
		}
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
		q := giteasql.New(tx)
		if err := q.SaveRepoCursors(ctx, giteasql.SaveRepoCursorsParams{ID: r.ID, Cursors: curJSON}); err != nil {
			return err
		}
		return q.ExtendLease(ctx, giteasql.ExtendLeaseParams{IntegrationID: c.integrationID, LeaseMinutes: leaseMinutes})
	})
	return linked, err
}
