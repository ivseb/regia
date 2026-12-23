package deploy

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/deploysql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/db"
)

// ---------------------------------------------------------------------------
// Deploy

var deployStatus = map[string]string{"running": "running", "in_progress": "running", "succeeded": "succeeded", "success": "succeeded",
	"synced": "succeeded", "healthy": "succeeded", "failed": "failed", "failure": "failed", "error": "failed",
	"rolled_back": "rolled_back", "rollback": "rolled_back",
	"waiting": "waiting", "pending": "waiting", "removed": "removed"}

var deploySources = map[string]bool{"gitops": true, "pipeline": true, "manual": true}

// IngestDeployment salva un deploy: per riferimento esterno (aggiornamenti di stato dello
// stesso deploy) o per servizio, ambiente, versione e istante.
func (s *Service) IngestDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, d contract.Deployment) error {
	_, err := s.ReceiveDeployment(ctx, tx, actor, d)
	return err
}

// ReceiveDeployment salva un deploy come IngestDeployment e restituisce anche il riepilogo
// per la risposta dell'API di push.
func (s *Service) ReceiveDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, d contract.Deployment) (*vulns.Receipt, error) {
	r := &deployReceipt{s: s, tx: tx, actor: actor, d: d}
	if err := r.validate(); err != nil {
		return nil, err
	}
	if err := r.resolveTarget(ctx); err != nil {
		return nil, err
	}
	var finished *time.Time
	if r.status != "running" {
		finished = &r.at
	}
	r.extRef = core.Clip(d.ExternalRef, 300)
	if strings.HasPrefix(r.extRef, "release:") {
		r.extRef = "x-" + r.extRef // riservato ai deploy dei rilasci
	}
	if r.status == "removed" {
		return s.removeDeployment(ctx, tx, actor, r.ref, r.envID, r.version, r.at)
	}
	if err := r.resolveChange(ctx); err != nil {
		return nil, err
	}
	if r.status == "waiting" {
		return s.waitDeployment(ctx, tx, actor, r.ref, r.envID, r.changeID, r.version, r.source, r.extRef, r.at, d)
	}
	id, inserted, err := r.save(ctx, finished)
	if err != nil {
		return nil, err
	}
	if err := r.afterSave(ctx); err != nil {
		return nil, err
	}
	if err := r.recordEffects(ctx, id, inserted); err != nil {
		return nil, err
	}
	return r.receipt(ctx, id, inserted), nil
}

// deployReceipt tiene i valori che i passi di ReceiveDeployment si passano.
type deployReceipt struct {
	s         *Service
	tx        pgx.Tx
	actor     engine.Actor
	d         contract.Deployment
	version   string
	status    string
	source    string
	health    string
	extRef    string
	st        core.Settings
	ref       vulns.SvcRef
	envID     string
	prod      bool
	at        time.Time
	changeID  string
	requestID string
}

func (r *deployReceipt) validate() error {
	r.version = core.Clip(r.d.Version, 200)
	if r.version == "" {
		return engine.Required("version", "serve la versione")
	}
	status, ok := deployStatus[strings.ToLower(strings.TrimSpace(r.d.Status))]
	if !ok {
		return engine.InvalidValue("status", "stato non ammesso (running, succeeded, failed, rolled_back, waiting, removed)")
	}
	r.status = status
	r.source = strings.ToLower(strings.TrimSpace(r.d.Source))
	if !deploySources[r.source] {
		r.source = "pipeline"
	}
	return nil
}

// resolveTarget risolve impostazioni, servizio e ambiente e controlla la salute dichiarata.
func (r *deployReceipt) resolveTarget(ctx context.Context) error {
	var err error
	if r.st, err = core.LoadSettings(ctx, r.tx); err != nil {
		return err
	}
	if r.ref, err = r.s.EnsureService(ctx, r.tx, r.actor, r.d.Service, "pipeline", true); err != nil {
		return err
	}
	role, err := serviceRole(ctx, r.tx, r.ref.Name)
	if err != nil {
		return err
	}
	if !role.Application() {
		return unsupportedVersion(ctx)
	}
	if err := core.Lock(ctx, r.tx, "dso/rel/"+r.ref.ID); err != nil {
		return err
	}
	if r.envID, r.prod, err = ensureEnv(ctx, r.tx, r.d.Environment, r.st); err != nil {
		return err
	}
	r.at = r.d.At
	if r.at.IsZero() {
		r.at = r.s.NowUTC()
	}
	if err := r.s.describeEnv(ctx, r.tx, r.envID, r.prod, r.d); err != nil {
		return err
	}
	r.health = strings.ToLower(strings.TrimSpace(r.d.Health))
	if r.health != "" && r.health != "healthy" && r.health != "degraded" && r.health != "unknown" {
		return engine.InvalidValue("health", "salute non ammessa (healthy, degraded, unknown)")
	}
	switch r.d.Exposure {
	case "", "internet", "restricted", "internal", "isolated":
	default:
		return engine.InvalidValue("exposure", "esposizione non ammessa (internet, restricted, internal, isolated)")
	}
	return nil
}

func (r *deployReceipt) resolveChange(ctx context.Context) error {
	var err error
	r.changeID, r.requestID, err = r.s.EnsureChange(ctx, r.tx, r.actor, r.d.ChangeNumber, r.d.ChangeTitle, r.d.ChangeAliases, r.st)
	if err != nil {
		return err
	}
	// Chi autorizza un arrivo parla di una versione che esiste: se nessuno l'ha mai pubblicata si registra,
	// altrimenti il change e la certificazione non avrebbero un rilascio da mostrare.
	if r.changeID != "" || r.d.ApprovedAt != nil || strings.TrimSpace(r.d.ApprovedBy) != "" {
		known, err := deploysql.New(r.tx).ServiceReleaseKnown(ctx, deploysql.ServiceReleaseKnownParams{ServiceID: r.ref.ID, Version: r.version})
		if err != nil {
			return err
		}
		if !known {
			if _, err := r.s.ReceiveRelease(ctx, r.tx, r.actor, contract.Release{Service: contract.Service{Name: r.ref.Name}, Version: r.version, Digest: r.d.Digest, At: r.at}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *deployReceipt) save(ctx context.Context, finished *time.Time) (string, bool, error) {
	d := r.d
	write := deploymentWrite{ID: db.NewID(), ApplicationID: core.IngestOptional(r.ref.AppID), EnvironmentID: r.envID, Version: r.version, Status: r.status, StartedAt: r.at,
		FinishedAt: finished, ServiceID: r.ref.ID, Digest: core.IngestOptional(core.Clip(d.Digest, 200)), Source: r.source, ChangeID: core.IngestOptional(r.changeID),
		RequestedBy: core.IngestOptional(core.Clip(d.RequestedBy, 200)), ApprovedBy: core.IngestOptional(core.Clip(d.ApprovedBy, 200)), ApprovedAt: d.ApprovedAt,
		ReworkFor: core.IngestOptional(core.Clip(strings.TrimSpace(d.ReworkFor), 200))}
	if r.extRef != "" {
		write.ExternalRef = &r.extRef
	}
	return saveDeployment(ctx, deploysql.New(r.tx), write)
}

// afterSave aggiorna l'installazione, chiude le attese e ricalcola i rilievi.
func (r *deployReceipt) afterSave(ctx context.Context) error {
	q := deploysql.New(r.tx)
	if r.status == "succeeded" || r.status == "running" {
		if err := markInstalled(ctx, r.tx, r.ref.ID, r.envID, r.at); err != nil {
			return err
		}
		if r.health != "" {
			if err := q.SetInstallationHealth(ctx, deploysql.SetInstallationHealthParams{ServiceID: r.ref.ID, EnvironmentID: r.envID, Health: r.health, At: &r.at}); err != nil {
				return err
			}
		}
		if u := vulns.CleanURL(r.d.URL); u != "" {
			if err := q.SetInstallationURL(ctx, deploysql.SetInstallationURLParams{ServiceID: r.ref.ID, EnvironmentID: r.envID, Url: &u}); err != nil {
				return err
			}
		}
		if r.d.Exposure != "" || r.d.Platform != "" {
			if err := q.SetInstallationReach(ctx, deploysql.SetInstallationReachParams{ServiceID: r.ref.ID, EnvironmentID: r.envID,
				Exposure: r.d.Exposure, Platform: strings.TrimSpace(r.d.Platform)}); err != nil {
				return err
			}
		}
	}
	if err := clearWaiting(ctx, r.tx, r.ref.ID, r.envID, r.extRef, r.version, r.status, r.at); err != nil {
		return err
	}
	if r.changeID != "" && r.prod && r.status == "succeeded" {
		if err := r.s.Eng.Emit(ctx, r.tx, plan.EventChangeInProduction, r.changeID); err != nil {
			return err
		}
	}
	// Anche fuori produzione: può essere cambiata la versione seguita (trackedVersion).
	return r.s.RefreshFindings(ctx, r.tx, r.ref.ID)
}

// recordEffects scrive l'attività sulla richiesta e il registro, solo per un deploy nuovo.
func (r *deployReceipt) recordEffects(ctx context.Context, id string, inserted bool) error {
	if inserted && r.requestID != "" {
		numEnv, err := deploysql.New(r.tx).ChangeNumberAndEnvironment(ctx, deploysql.ChangeNumberAndEnvironmentParams{ChangeID: r.changeID, EnvironmentID: r.envID})
		if err != nil {
			return err
		}
		if err := engine.AddActivity(ctx, r.tx, r.requestID, r.actor.MemberID, "release", "devsecops",
			releaseActivityPayload{Service: r.ref.Name, Version: r.version, Environment: numEnv.Name, Change: numEnv.Number}, nil); err != nil {
			return err
		}
	}
	if inserted {
		return core.AuditDeployPayload(ctx, r.tx, r.actor, "devsecops.deployment", "deployment", id, DeploymentAudit{Service: r.ref.ID, Environment: r.envID, Status: r.status, Change: core.IngestOptional(r.changeID)})
	}
	return nil
}

func (r *deployReceipt) receipt(ctx context.Context, id string, inserted bool) *vulns.Receipt {
	rc := &vulns.Receipt{Kind: "deployment", ID: id, Service: r.ref.Name, ServiceID: r.ref.ID, Application: r.ref.AppID, Production: r.prod, Created: inserted, Changed: true}
	if name, err := deploysql.New(r.tx).EnvironmentName(ctx, r.envID); err == nil {
		rc.Environment = name
	}
	rc.Summary = fmt.Sprintf("%s %s in %s: %s", r.ref.Name, r.version, rc.Environment, r.status)
	return rc
}

// prodVersion è la versione in produzione del servizio all'istante indicato: l'ultimo deploy
// riuscito (o in corso) in un ambiente di produzione.
func prodVersion(ctx context.Context, tx pgx.Tx, serviceID string, at time.Time) (string, error) {
	v, err := deploysql.New(tx).ProductionVersionAt(ctx, deploysql.ProductionVersionAtParams{ServiceID: &serviceID, At: at})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// TrackedVersion è la versione su cui si seguono le vulnerabilità del servizio: quella in
// produzione; se non è in produzione, quella che gira nell'ambiente più vicino; se non risulta
// installato da nessuna parte, l'ultima pubblicata; se non ha mai pubblicato, l'ultima analizzata
// (non di un ramo). Un'applicazione che si distribuisce soltanto ha comunque vulnerabilità da
// correggere, e si chiudono con la versione nuova.
func TrackedVersion(ctx context.Context, tx pgx.Tx, serviceID string, at time.Time) (string, error) {
	v, err := prodVersion(ctx, tx, serviceID, at)
	if err != nil || v != "" {
		return v, err
	}
	// Testuale: la sottoquery dei deploy in corso è un frammento condiviso (envRunningSQL).
	err = tx.QueryRow(ctx, `select version from (
			(select run.version, 0 as pri from (`+vulns.EnvRunningSQL("d.service_id = $1")+`) run order by run.ordinal desc, run.started_at desc limit 1)
			union all
			(select r.version, 1 from releases r where r.service_id = $1 and r.released_at <= $2 and r.withdrawn_at is null order by r.released_at desc, r.id desc limit 1)
			union all
			(select vr.version, 2 from vuln_reports vr where vr.service_id = $1 and vr.branch = '' and vr.scanned_at <= $2 order by vr.scanned_at desc limit 1)
		) x order by pri limit 1`, serviceID, at).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	return v, err
}

// RefreshFindings allinea lo stato dei finding del servizio alla versione seguita (trackedVersion):
// aperti quelli dell'ultimo report (per scanner) di quella versione e di quelle che girano nelle altre
// produzioni, corretti gli altri. Le decisioni di una persona (accettato, falso positivo) non si toccano.
func (s *Service) RefreshFindings(ctx context.Context, tx pgx.Tx, serviceID string) error {
	if err := s.RefreshStatus(ctx, tx, serviceID); err != nil {
		return err
	}
	// Ciclo di vita, scadenze e team (vulnlife.go).
	return s.SyncVulnLifecycle(ctx, tx, serviceID)
}

// RefreshStatus riallinea lo stato dei finding del servizio alla versione seguita, senza
// toccare il ciclo di vita, le scadenze e il team (per questi c'è RefreshFindings).
func (s *Service) RefreshStatus(ctx context.Context, tx pgx.Tx, serviceID string) error {
	v, err := TrackedVersion(ctx, tx, serviceID, s.NowUTC().Add(time.Minute))
	if err != nil || v == "" {
		return err
	}
	// Con più produzioni una segnalazione basta per riaprire, anche se
	// un'altra sede non ha ancora un report. Per chiudere occorre invece
	// una verifica della fonte originaria su ogni versione seguita.
	// Durante un deploy resta valida anche la versione confermata prima
	// dell'avvio, fino a quando il cambio si conclude.
	// Testuale: come in trackedVersion, la sottoquery dei deploy in corso è un frammento condiviso (envRunningSQL).
	_, err = tx.Exec(ctx, `
		with versions as (
			select lower($2::text) as v union select lower(run.version) from (`+vulns.EnvRunningSQL("d.service_id = $1")+`) run where run.is_production
			union select lower(run.version) from (`+vulns.EnvRunningSQL("d.service_id = $1 and d.status = 'succeeded'")+`) run where run.is_production
		), rep as (
			select distinct on (lower(version), scanner) id,lower(version) as v,scanner
			from vuln_reports where service_id = $1 and lower(version) in (select v from versions)
			order by lower(version), scanner, scanned_at desc,received_at desc,id desc
		), cur as (
			select distinct l.finding_id from vuln_report_findings l join rep on rep.id = l.report_id
		), covered as (
			select scanner from rep group by scanner having count(*)=(select count(*) from versions)
		)
		update findings f set status = case when exists (select 1 from cur where cur.finding_id = f.id) then 'open' else 'fixed' end
		where f.service_id = $1 and f.category = 'vulnerability' and f.status in ('open', 'fixed')
		  and (f.status = 'fixed' or f.source in (select scanner from covered))
		  and (f.status = 'open') is distinct from exists (select 1 from cur where cur.finding_id = f.id)`, serviceID, v)
	return err
}
