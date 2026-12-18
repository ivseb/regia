package devsecops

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
	"regia/internal/platform/sqlval"
)

// Ciò che deve ancora succedere: le versioni candidate o approvate non ancora uscite e le installazioni
// approvate non ancora fatte. Finché aspettano, Regia conta le vulnerabilità della versione che gira.

// ingestCandidate salva una versione proposta, approvata o ritirata.
func (s *Service) ingestCandidate(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref svcRef, r contract.Release, version string, checks []contract.CheckResult, st Settings) (*Receipt, error) {
	at := r.At
	if at.IsZero() {
		at = s.now()
	}
	rc := &Receipt{Kind: "release", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID, Summary: fmt.Sprintf("%s %s: già nota", ref.Name, version)}
	var released string
	err := tx.QueryRow(ctx, "select id::text from releases where service_id = $1 and lower(version) = lower($2) order by released_at desc limit 1", ref.ID, version).Scan(&released)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if released != "" {
		rc.ID = released
		if r.State != "withdrawn" {
			return rc, nil // già uscita: un evento arrivato tardi non la riporta indietro
		}
		tag, err := tx.Exec(ctx, "update releases set withdrawn_at = $3 where service_id = $1 and lower(version) = lower($2) and withdrawn_at is null", ref.ID, version, at)
		if err != nil {
			return nil, err
		}
		rc.Changed, rc.Summary = tag.RowsAffected() > 0, fmt.Sprintf("%s %s ritirata", ref.Name, version)
		if rc.Changed {
			if err := s.refreshFindings(ctx, tx, ref.ID); err != nil {
				return nil, err
			}
			return rc, auditEvent(ctx, tx, actor, "devsecops.release_withdrawn", "release", released, map[string]any{"service": ref.ID, "version": version})
		}
		return rc, nil
	}
	changeID, _, err := s.ensureChange(ctx, tx, actor, r.ChangeNumber, r.ChangeTitle, r.ChangeAliases, st)
	if err != nil {
		return nil, err
	}
	if err := markProvisional(ctx, tx, changeID, r.ChangeProvisional); err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(checks)
	err = tx.QueryRow(ctx, `insert into release_candidates (tenant_id, service_id, version, state, commit, change_id, approved_by, approved_at, pull_request, url, checks, planned_for, at)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		on conflict (tenant_id, service_id, lower(version)) do update set state = excluded.state, commit = coalesce(nullif(excluded.commit, ''), release_candidates.commit),
			change_id = coalesce(excluded.change_id, release_candidates.change_id), approved_by = coalesce(excluded.approved_by, release_candidates.approved_by),
			approved_at = coalesce(excluded.approved_at, release_candidates.approved_at), pull_request = coalesce(excluded.pull_request, release_candidates.pull_request),
			url = coalesce(excluded.url, release_candidates.url), checks = case when excluded.checks = '[]'::jsonb then release_candidates.checks else excluded.checks end,
			planned_for = coalesce(excluded.planned_for, release_candidates.planned_for), at = excluded.at, received_at = now()
		where release_candidates.at <= excluded.at
		returning id::text, (xmax = 0)`,
		ref.ID, version, r.State, clip(r.Commit, 80), sqlval.NullableTrim(changeID), sqlval.NullableTrim(clip(r.ApprovedBy, 200)), approvedAt(r.ApprovedAt, r.State, at),
		sqlval.NullableTrim(cleanURL(r.PullRequest)), sqlval.NullableTrim(cleanURL(r.ReleaseURL)), raw, r.PlannedFor, at.UTC()).Scan(&rc.ID, &rc.Created)
	if errors.Is(err, pgx.ErrNoRows) {
		return rc, nil
	}
	if err != nil {
		return nil, err
	}
	rc.Changed = true
	rc.Summary = fmt.Sprintf("%s %s: %s", ref.Name, version, map[string]string{"candidate": "candidata", "approved": "approvata", "withdrawn": "ritirata"}[r.State])
	return rc, auditEvent(ctx, tx, actor, "devsecops.release_candidate", "release_candidate", rc.ID,
		map[string]any{"service": ref.ID, "version": version, "state": r.State, "change": sqlval.NullableTrim(changeID)})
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
	var number, commit string
	var by, pull *string
	var at, planned *time.Time
	var provisional bool
	err := tx.QueryRow(ctx, `with del as (delete from release_candidates where service_id = $1 and lower(version) = lower($2) returning *)
		select coalesce(c.number, ''), coalesce(c.provisional, false), del.commit, del.approved_by, del.approved_at, del.pull_request, del.planned_for
		from del left join changes c on c.tenant_id = del.tenant_id and c.id = del.change_id`, serviceID, r.Version).
		Scan(&number, &provisional, &commit, &by, &at, &pull, &planned)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(r.ChangeNumber) == "" {
		r.ChangeNumber, r.ChangeProvisional = number, provisional
	}
	if r.Commit == "" {
		r.Commit = commit
	}
	if r.ApprovedBy == "" && r.ApprovedAt == nil {
		r.ApprovedBy, r.ApprovedAt = sqlval.Deref(by), at
	}
	if r.PullRequest == "" {
		r.PullRequest = sqlval.Deref(pull)
	}
	if r.PlannedFor == nil {
		r.PlannedFor = planned
	}
	return nil
}

func markProvisional(ctx context.Context, tx pgx.Tx, changeID string, provisional bool) error {
	if changeID == "" {
		return nil
	}
	_, err := tx.Exec(ctx, "update changes set provisional = $2 where id = $1 and provisional <> $2", changeID, provisional)
	return err
}

// describeEnv segna un ambiente temporaneo. Un ambiente di produzione, o che ha già avuto deploy non
// temporanei, non lo diventa: sparirebbe dai numeri.
func (s *Service) describeEnv(ctx context.Context, tx pgx.Tx, envID string, prod bool, d contract.Deployment) error {
	if !d.Temporary || prod {
		return nil
	}
	_, err := tx.Exec(ctx, `update environments e set temporary = true, branch = coalesce(nullif($2, ''), branch), expires_at = coalesce($3, expires_at)
		where e.id = $1 and (e.temporary or not exists (select 1 from deployments x where x.environment_id = e.id))`, envID, cleanRef(d.Branch), d.ExpiresAt)
	return err
}

// waitDeployment registra un'installazione approvata e non ancora fatta.
func (s *Service) waitDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref svcRef, envID, changeID, version, source, extRef string, at time.Time, d contract.Deployment) (*Receipt, error) {
	rc := &Receipt{Kind: "deployment", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID}
	if err := tx.QueryRow(ctx, "select name, is_production from environments where id = $1", envID).Scan(&rc.Environment, &rc.Production); err != nil {
		return nil, err
	}
	rc.Summary = fmt.Sprintf("%s %s in %s: in attesa", ref.Name, version, rc.Environment)
	// Già installata, o superata da ciò che è arrivato dopo: l'attesa è un evento arrivato tardi.
	var done bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from deployments_live where service_id = $1 and environment_id = $2 and status in ('succeeded', 'running')
		and (started_at >= $4 or lower(version) = lower($3) and started_at = (select max(x.started_at) from deployments_live x where x.service_id = $1 and x.environment_id = $2 and x.status in ('succeeded', 'running'))))`,
		ref.ID, envID, version, at).Scan(&done); err != nil {
		return nil, err
	}
	if done {
		rc.Summary = fmt.Sprintf("%s %s in %s: già installata o superata", ref.Name, version, rc.Environment)
		return rc, nil
	}
	err := tx.QueryRow(ctx, `insert into deployments_waiting (tenant_id, service_id, environment_id, version, source, external_ref, change_id, requested_by, approved_by, approved_at, note, at)
		values (app_tenant(), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		on conflict (tenant_id, service_id, environment_id) do update set version = excluded.version, source = excluded.source, external_ref = excluded.external_ref,
			change_id = excluded.change_id, requested_by = excluded.requested_by, approved_by = excluded.approved_by, approved_at = excluded.approved_at,
			note = excluded.note, at = excluded.at, received_at = now()
		where deployments_waiting.at <= excluded.at
		returning id::text, (xmax = 0)`, ref.ID, envID, version, source, extRef, sqlval.NullableTrim(changeID), sqlval.NullableTrim(clip(d.RequestedBy, 200)),
		sqlval.NullableTrim(clip(d.ApprovedBy, 200)), d.ApprovedAt, clip(strings.TrimSpace(d.Note), 300), at.UTC()).Scan(&rc.ID, &rc.Created)
	if errors.Is(err, pgx.ErrNoRows) {
		return rc, nil
	}
	if err != nil {
		return nil, err
	}
	rc.Changed = true
	if !rc.Created {
		return rc, nil
	}
	return rc, auditEvent(ctx, tx, actor, "devsecops.deployment_waiting", "deployment", rc.ID, map[string]any{"service": ref.ID, "environment": envID, "version": version})
}

// clearWaiting toglie l'attesa quando l'installazione riesce (la stessa, la stessa versione o una successiva)
// o quando la stessa installazione fallisce: il fallimento si vede nella casella dell'ambiente.
func clearWaiting(ctx context.Context, tx pgx.Tx, serviceID, envID, extRef, version, status string, at time.Time) error {
	_, err := tx.Exec(ctx, `delete from deployments_waiting where service_id = $1 and environment_id = $2
		and (($3 <> '' and external_ref = $3) or ($5 in ('succeeded', 'running') and (lower(version) = lower($4) or at <= $6)))`,
		serviceID, envID, extRef, version, status, at)
	return err
}

// removeDeployment: qui il servizio non gira più. È la dismissione dell'installazione, detta dalla pipeline.
func (s *Service) removeDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, ref svcRef, envID, version string, at time.Time) (*Receipt, error) {
	rc := &Receipt{Kind: "deployment", Service: ref.Name, ServiceID: ref.ID, Application: ref.AppID}
	if err := tx.QueryRow(ctx, "select name, is_production from environments where id = $1", envID).Scan(&rc.Environment, &rc.Production); err != nil {
		return nil, err
	}
	rc.Summary = fmt.Sprintf("%s non gira più in %s", ref.Name, rc.Environment)
	// Solo se dopo non è arrivato un altro deploy: un evento vecchio non spegne ciò che gira.
	err := tx.QueryRow(ctx, `update installations i set retired_at = $3, retired_by = null, retired_note = 'Detto dalla pipeline', updated_at = now()
		where i.service_id = $1 and i.environment_id = $2 and i.retired_at is null
		  and not exists (select 1 from deployments d where d.service_id = $1 and d.environment_id = $2 and d.status in ('succeeded', 'running') and d.started_at > $3)
		returning i.id::text`, ref.ID, envID, at).Scan(&rc.ID)
	if errors.Is(err, pgx.ErrNoRows) {
		return rc, nil
	}
	if err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, "delete from deployments_waiting where service_id = $1 and environment_id = $2 and at <= $3", ref.ID, envID, at); err != nil {
		return nil, err
	}
	if err := s.refreshFindings(ctx, tx, ref.ID); err != nil {
		return nil, err
	}
	rc.Changed = true
	return rc, auditEvent(ctx, tx, actor, "devsecops.installation.retire", "installation", rc.ID, map[string]any{"service": ref.ID, "environment": envID, "version": version, "by": "pipeline"})
}
