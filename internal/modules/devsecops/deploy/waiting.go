package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// Ciò che deve ancora succedere: le versioni candidate o approvate non ancora uscite e le installazioni
// approvate non ancora fatte. Finché aspettano, Regia conta le vulnerabilità della versione che gira.

// ingestCandidate salva una versione proposta, approvata o ritirata.
func (s *Service) ingestCandidate(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref vulns.SvcRef, r contract.Release, version string, checks []contract.CheckResult, st core.Settings) (*vulns.Receipt, error) {
	at := r.At
	if at.IsZero() {
		at = s.NowUTC()
	}
	rc := &vulns.Receipt{Kind: "release", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Summary: fmt.Sprintf("%s %s: già nota", ref.Name, version)}
	q := deploysql.New(tx)
	released, err := q.ReleaseIDByVersion(ctx, deploysql.ReleaseIDByVersionParams{ServiceID: ref.ID, Version: version})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if released != "" {
		rc.ID = released
		if r.State != "withdrawn" {
			return rc, nil // già uscita: un evento arrivato tardi non la riporta indietro
		}
		withdrawn, err := q.WithdrawRelease(ctx, deploysql.WithdrawReleaseParams{ServiceID: ref.ID, Version: version, At: &at})
		if err != nil {
			return nil, err
		}
		rc.Changed, rc.Summary = withdrawn > 0, fmt.Sprintf("%s %s ritirata", ref.Name, version)
		if rc.Changed {
			if err := s.RefreshFindings(ctx, tx, ref.ID); err != nil {
				return nil, err
			}
			return rc, core.AuditDeployPayload(ctx, tx, actor, "devsecops.release_withdrawn", "release", released, releaseWithdrawnAudit{Service: ref.ID, Version: version})
		}
		return rc, nil
	}
	changeID, _, err := s.EnsureChange(ctx, tx, actor, r.ChangeNumber, r.ChangeTitle, r.ChangeAliases, st)
	if err != nil {
		return nil, err
	}
	if err := markProvisional(ctx, tx, changeID, r.ChangeProvisional); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(checks)
	saved, err := q.UpsertReleaseCandidate(ctx, deploysql.UpsertReleaseCandidateParams{ServiceID: ref.ID, Version: version, State: r.State, Commit: core.Clip(r.Commit, 80),
		ChangeID: core.IngestOptional(changeID), ApprovedBy: core.IngestOptional(core.Clip(r.ApprovedBy, 200)), ApprovedAt: approvedAt(r.ApprovedAt, r.State, at),
		PullRequest: core.IngestOptional(vulns.CleanURL(r.PullRequest)), Url: core.IngestOptional(vulns.CleanURL(r.ReleaseURL)), Checks: raw, PlannedFor: r.PlannedFor, At: at.UTC()})
	if errors.Is(err, pgx.ErrNoRows) {
		return rc, nil
	}
	if err != nil {
		return nil, err
	}
	rc.ID, rc.Created = saved.ID, saved.Inserted
	rc.Changed = true
	rc.Summary = fmt.Sprintf("%s %s: %s", ref.Name, version, map[string]string{"candidate": "candidata", "approved": "approvata", "withdrawn": "ritirata"}[r.State])
	return rc, core.AuditDeployPayload(ctx, tx, actor, "devsecops.release_candidate", "release_candidate", rc.ID,
		ReleaseCandidateAudit{Service: ref.ID, Version: version, State: r.State, Change: core.IngestOptional(changeID)})
}

func approvedAt(given *time.Time, state string, at time.Time) *time.Time {
	if given == nil && state == "approved" {
		return &at
	}
	return given
}

// publishCandidate: la versione è uscita. Change, commit, approvazione e data prevista che il rilascio non
// ripete arrivano dalla candidata.
func (s *Service) publishCandidate(ctx context.Context, tx pgx.Tx, serviceID string, r *contract.Release) error {
	taken, err := deploysql.New(tx).TakeReleaseCandidate(ctx, deploysql.TakeReleaseCandidateParams{ServiceID: serviceID, Version: r.Version})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(r.ChangeNumber) == "" {
		r.ChangeNumber, r.ChangeProvisional = taken.Number, taken.Provisional
	}
	if r.Commit == "" {
		r.Commit = taken.Commit
	}
	if r.ApprovedBy == "" && r.ApprovedAt == nil {
		r.ApprovedBy, r.ApprovedAt = sqlval.Deref(taken.ApprovedBy), taken.ApprovedAt
	}
	if r.PullRequest == "" {
		r.PullRequest = sqlval.Deref(taken.PullRequest)
	}
	if r.PlannedFor == nil {
		r.PlannedFor = taken.PlannedFor
	}
	return nil
}

func markProvisional(ctx context.Context, tx pgx.Tx, changeID string, provisional bool) error {
	if changeID == "" {
		return nil
	}
	return deploysql.New(tx).SetChangeProvisional(ctx, deploysql.SetChangeProvisionalParams{ID: changeID, Provisional: provisional})
}

// describeEnv segna un ambiente temporaneo. Un ambiente di produzione, o che ha già avuto deploy non
// temporanei, non lo diventa: sparirebbe dai numeri.
func (s *Service) describeEnv(ctx context.Context, tx pgx.Tx, envID string, prod bool, d contract.Deployment) error {
	if !d.Temporary || prod {
		return nil
	}
	return deploysql.New(tx).MarkTemporaryEnvironment(ctx, deploysql.MarkTemporaryEnvironmentParams{ID: envID, Branch: vulns.CleanRef(d.Branch), ExpiresAt: d.ExpiresAt})
}

// waitDeployment registra un'installazione approvata e non ancora fatta.
func (s *Service) waitDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref vulns.SvcRef, envID, changeID, version, source, extRef string, at time.Time, d contract.Deployment) (*vulns.Receipt, error) {
	rc := &vulns.Receipt{Kind: "deployment", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID}
	q := deploysql.New(tx)
	env, err := q.EnvironmentNameAndProduction(ctx, envID)
	if err != nil {
		return nil, err
	}
	rc.Environment, rc.Production = env.Name, env.IsProduction
	rc.Summary = fmt.Sprintf("%s %s in %s: in attesa", ref.Name, version, rc.Environment)
	// Già installata, o superata da ciò che è arrivato dopo: l'attesa è un evento arrivato tardi.
	done, err := q.DeploymentAlreadyDone(ctx, deploysql.DeploymentAlreadyDoneParams{ServiceID: &ref.ID, EnvironmentID: &envID, Version: &version, At: &at})
	if err != nil {
		return nil, err
	}
	if done {
		rc.Summary = fmt.Sprintf("%s %s in %s: già installata o superata", ref.Name, version, rc.Environment)
		return rc, nil
	}
	saved, err := q.UpsertWaitingDeployment(ctx, deploysql.UpsertWaitingDeploymentParams{ServiceID: ref.ID, EnvironmentID: envID, Version: version, Source: source,
		ExternalRef: extRef, ChangeID: core.IngestOptional(changeID), RequestedBy: core.IngestOptional(core.Clip(d.RequestedBy, 200)), ApprovedBy: core.IngestOptional(core.Clip(d.ApprovedBy, 200)),
		ApprovedAt: d.ApprovedAt, Note: core.Clip(strings.TrimSpace(d.Note), 300), At: at.UTC()})
	if errors.Is(err, pgx.ErrNoRows) {
		return rc, nil
	}
	if err != nil {
		return nil, err
	}
	rc.ID, rc.Created = saved.ID, saved.Inserted
	rc.Changed = true
	if !rc.Created {
		return rc, nil
	}
	return rc, core.AuditDeployPayload(ctx, tx, actor, "devsecops.deployment_waiting", "deployment", rc.ID, deploymentWaitingAudit{Service: ref.ID, Environment: envID, Version: version})
}

// clearWaiting toglie l'attesa quando l'installazione riesce (la stessa, la stessa versione o una successiva)
// o quando la stessa installazione fallisce: il fallimento si vede nella casella dell'ambiente.
func clearWaiting(ctx context.Context, tx pgx.Tx, serviceID, envID, extRef, version, status string, at time.Time) error {
	return deploysql.New(tx).ClearWaitingDeployments(ctx, deploysql.ClearWaitingDeploymentsParams{ServiceID: serviceID, EnvironmentID: envID, ExternalRef: extRef,
		Version: version, Status: status, At: at})
}

// removeDeployment: qui il servizio non gira più. È la dismissione dell'installazione, detta dalla pipeline.
func (s *Service) removeDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref vulns.SvcRef, envID, version string, at time.Time) (*vulns.Receipt, error) {
	rc := &vulns.Receipt{Kind: "deployment", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID}
	q := deploysql.New(tx)
	env, err := q.EnvironmentNameAndProduction(ctx, envID)
	if err != nil {
		return nil, err
	}
	rc.Environment, rc.Production = env.Name, env.IsProduction
	rc.Summary = fmt.Sprintf("%s non gira più in %s", ref.Name, rc.Environment)
	// Solo se dopo non è arrivato un altro deploy: un evento vecchio non spegne ciò che gira.
	retired, err := q.RetireInstallationByPipeline(ctx, deploysql.RetireInstallationByPipelineParams{ServiceID: ref.ID, EnvironmentID: envID, At: &at})
	if errors.Is(err, pgx.ErrNoRows) {
		return rc, nil
	}
	if err != nil {
		return nil, err
	}
	rc.ID = retired
	if err := q.DeleteWaitingBefore(ctx, deploysql.DeleteWaitingBeforeParams{ServiceID: ref.ID, EnvironmentID: envID, At: at}); err != nil {
		return nil, err
	}
	if err := s.RefreshFindings(ctx, tx, ref.ID); err != nil {
		return nil, err
	}
	rc.Changed = true
	return rc, core.AuditDeployPayload(ctx, tx, actor, "devsecops.installation.retire", "installation", rc.ID, installationRetireAudit{Service: ref.ID, Environment: envID, Version: version, By: "pipeline"})
}

// deploymentWrite è ciò che si scrive di un deploy ricevuto. Con ExternalRef il deploy si riconosce per
// riferimento esterno, altrimenti per servizio, ambiente, versione e istante di inizio.
type deploymentWrite struct {
	ID, EnvironmentID, Version, Status, ServiceID, Source string
	ApplicationID, Digest, ChangeID                       *string
	RequestedBy, ApprovedBy, ReworkFor, ExternalRef       *string
	StartedAt                                             time.Time
	FinishedAt, ApprovedAt                                *time.Time
}

// saveDeployment inserisce il deploy o aggiorna quello già ricevuto: un aggiornamento che non ripete
// change e approvazione non li cancella (lo garantisce la query).
func saveDeployment(ctx context.Context, q *deploysql.Queries, w deploymentWrite) (id string, inserted bool, err error) {
	if w.ExternalRef != nil {
		saved, err := q.UpsertDeploymentByRef(ctx, deploysql.UpsertDeploymentByRefParams{ID: w.ID, ApplicationID: w.ApplicationID, EnvironmentID: w.EnvironmentID,
			Version: w.Version, Status: w.Status, StartedAt: w.StartedAt, FinishedAt: w.FinishedAt, ExternalRef: w.ExternalRef, ServiceID: &w.ServiceID, Digest: w.Digest,
			Source: &w.Source, ChangeID: w.ChangeID, RequestedBy: w.RequestedBy, ApprovedBy: w.ApprovedBy, ApprovedAt: w.ApprovedAt, ReworkFor: w.ReworkFor})
		return saved.ID, saved.Inserted, err
	}
	saved, err := q.UpsertDeploymentByStart(ctx, deploysql.UpsertDeploymentByStartParams{ID: w.ID, ApplicationID: w.ApplicationID, EnvironmentID: w.EnvironmentID,
		Version: w.Version, Status: w.Status, StartedAt: w.StartedAt, FinishedAt: w.FinishedAt, ServiceID: &w.ServiceID, Digest: w.Digest,
		Source: &w.Source, ChangeID: w.ChangeID, RequestedBy: w.RequestedBy, ApprovedBy: w.ApprovedBy, ApprovedAt: w.ApprovedAt, ReworkFor: w.ReworkFor})
	return saved.ID, saved.Inserted, err
}
