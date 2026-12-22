package devsecops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/platform/sqlval"
)

// PruneReleases toglie i rilasci del servizio che keep scarta (contract.ReleasePruner), col
// deploy che ciascuno aveva creato. Se ne ha tolti, ricalcola tutta la
// finestra delle metriche DORA, così la frequenza dei rilasci non conta più quelli scartati.
func (s *Service) PruneReleases(ctx context.Context, tx pgx.Tx, actor engine.Actor, svc contract.Service, keep func(releaseURL string) bool) (int, error) {
	q := releasesql.New(tx)
	serviceID, err := q.ServiceIDByName(ctx, svc.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	released, err := q.ServiceReleaseURLs(ctx, serviceID)
	if err != nil {
		return 0, err
	}
	var drop []string
	for _, r := range released {
		if !keep(sqlval.Deref(r.ReleaseUrl)) {
			drop = append(drop, r.ID)
		}
	}
	if len(drop) == 0 {
		return 0, nil
	}
	// Il deploy che ogni rilascio porta con sé (source release) va via col rilascio: lasciato lì,
	// senza rilascio, risulterebbe la versione che gira nell'ambiente (il tag del chart Helm al
	// posto della versione del servizio). I deploy dichiarati da pipeline o GitOps restano.
	if err := q.DeleteReleasesDeployments(ctx, drop); err != nil {
		return 0, err
	}
	if err := q.DeleteReleases(ctx, drop); err != nil {
		return 0, err
	}
	if err := s.RefreshFindings(ctx, tx, serviceID); err != nil {
		return 0, err
	}
	if err := s.RefreshStatus(ctx, tx, serviceID); err != nil {
		return 0, err
	}
	if _, err := s.RecomputeDora(ctx, tx, true); err != nil {
		return 0, err
	}
	return len(drop), releaseAuditPayload(ctx, tx, actor, "devsecops.releases_pruned", "service", serviceID, releasesPrunedAudit{Service: svc.Name, Releases: len(drop)})
}
