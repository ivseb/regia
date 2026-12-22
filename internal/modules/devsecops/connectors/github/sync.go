package github

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/commitsync"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/connectors/profile"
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
