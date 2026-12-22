package gitea

import (
	"context"
	"encoding/json"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/connectors/gitea/internal/giteasql"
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
		if err := deliverReleases(ctx, tx, ing, act, r, objs); err != nil {
			return err
		}
		n, err := deliverCommits(ctx, tx, ing, act, r, objs)
		linked = n
		if err != nil {
			return err
		}
		if err := deliverBranchesAndUpdates(ctx, tx, ing, act, objs); err != nil {
			return err
		}
		q := giteasql.New(tx)
		if err := q.SaveRepoCursors(ctx, giteasql.SaveRepoCursorsParams{ID: r.ID, Cursors: curJSON}); err != nil {
			return err
		}
		return q.ExtendLease(ctx, giteasql.ExtendLeaseParams{IntegrationID: c.integrationID, LeaseMinutes: leaseMinutes})
	})
	return linked, err
}

// deliverReleases consegna il servizio, le release con distinta e vulnerabilità e il check run.
func deliverReleases(ctx context.Context, tx pgx.Tx, ing contract.Ingestor, act engine.Actor, r repoRow, objs repoObjects) error {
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
	return nil
}

// deliverCommits consegna i commit e il loro registro; restituisce i collegamenti nuovi.
func deliverCommits(ctx context.Context, tx pgx.Tx, ing contract.Ingestor, act engine.Actor, r repoRow, objs repoObjects) (int, error) {
	linked := 0
	if ci, ok := ing.(contract.CommitIngestor); ok && len(objs.commits) > 0 {
		n, err := ci.IngestCommits(ctx, tx, act, serviceOf(r.Repo), objs.commits)
		if err != nil {
			return 0, err
		}
		linked = n
	}
	return linked, ingestCommitLog(ctx, tx, ing, act, serviceOf(r.Repo), objs.commitLog)
}

// deliverBranchesAndUpdates consegna rami, controlli delle pull request, aggiornamenti delle dipendenze e file di Renovate.
func deliverBranchesAndUpdates(ctx context.Context, tx pgx.Tx, ing contract.Ingestor, act engine.Actor, objs repoObjects) error {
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
