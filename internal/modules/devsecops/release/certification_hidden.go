package release

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/modules/devsecops/vulns"
)

// Riservatezza dell'applicazione nella certificazione di un change (plan/confidential.go).

const certReleasesWhere = "r.id in (select rc.release_id from release_changes rc where rc.change_id = $1) order by r.released_at, sv.name"

// certHidden dice se il change ha rilasci o piani di un'applicazione riservata che chi legge non vede (hidden) e
// se ne ha di altre applicazioni che invece vede (visible). Se è tutto nascosto, per chi legge il change non esiste.
func (s *Service) certHidden(ctx context.Context, tx pgx.Tx, changeID string) (hidden, visible bool, err error) {
	rels, err := vulns.LoadReleases(ctx, tx, certReleasesWhere, changeID)
	if err != nil {
		return false, false, err
	}
	plans, err := s.LoadPlans(ctx, tx, "p.change_id = $1 order by p.created_at", changeID)
	if err != nil {
		return false, false, err
	}
	shownRels, err := plan.VisibleReleases(ctx, tx, rels)
	if err != nil {
		return false, false, err
	}
	shownPlans, err := plan.VisiblePlans(ctx, tx, plans)
	if err != nil {
		return false, false, err
	}
	hidden = len(shownRels) < len(rels) || len(shownPlans) < len(plans)
	return hidden, len(shownRels)+len(shownPlans) > 0, nil
}

// certReadable risponde engine.ErrNotFound se il change è tutto di un'applicazione riservata nascosta a chi
// legge; con strict anche se ne ha solo una parte (per scriverci: un'istantanea con dei pezzi in meno sarebbe
// poi quella che legge chi li vede). Restituisce se qualcosa gli è nascosto.
func (s *Service) certReadable(ctx context.Context, tx pgx.Tx, changeID string, strict bool) (bool, error) {
	hidden, visible, err := s.certHidden(ctx, tx, changeID)
	if err != nil {
		return false, err
	}
	if hidden && (strict || !visible) {
		return true, engine.ErrNotFound
	}
	return hidden, nil
}
