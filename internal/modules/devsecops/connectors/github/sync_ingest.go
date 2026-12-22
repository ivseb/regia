package github

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/github/internal/githubsql"
	"regia/internal/modules/devsecops/connectors/profile"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/platform/db"
)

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
