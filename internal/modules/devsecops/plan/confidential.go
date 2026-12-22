package plan

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/plansql"
	"regia/internal/modules/devsecops/vulns"
	"regia/internal/platform/sqlval"
)

// Riservatezza dell'applicazione (core/confidential.go): chi non vede l'applicazione non vede
// nemmeno i suoi rilasci e i suoi piani. Il caricamento comune dei piani (LoadPlans) serve anche
// agli invii delle pipeline, che devono trovarli comunque: il filtro sta qui, dove si legge o si
// scrive per una persona.

// TargetReadable risponde engine.ErrNotFound se l'identificativo di un rilascio o di un piano è di
// un'applicazione riservata nascosta a chi legge. Va chiamata prima di modificare qualunque dato.
func TargetReadable(ctx context.Context, tx pgx.Tx, id string) error {
	if !engine.IsUUID(id) {
		return nil
	}
	hidden, err := plansql.New(tx).HiddenReleaseTarget(ctx, id)
	if err != nil {
		return err
	}
	if hidden {
		return engine.ErrNotFound
	}
	return nil
}

// ItemReadable è TargetReadable per un elemento collegato a mano, che appartiene a un rilascio o a un piano.
func ItemReadable(ctx context.Context, tx pgx.Tx, itemID string) error {
	if !engine.IsUUID(itemID) {
		return nil
	}
	owner, err := plansql.New(tx).ManualItemOwner(ctx, itemID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, target := range []*string{owner.ReleaseID, owner.PlanID} {
		if target == nil {
			continue
		}
		if err := TargetReadable(ctx, tx, *target); err != nil {
			return err
		}
	}
	return nil
}

// VisiblePlans toglie dai piani quelli di un'applicazione riservata che chi legge non vede.
func VisiblePlans(ctx context.Context, tx pgx.Tx, plans []PlanView) ([]PlanView, error) {
	apps, svcs := []string{}, []string{}
	for _, p := range plans {
		apps = append(apps, sqlval.Deref(p.ApplicationID))
		svcs = append(svcs, sqlval.Deref(p.ServiceID))
	}
	hiddenApps, err := core.HiddenApps(ctx, tx, apps)
	if err != nil {
		return nil, err
	}
	hiddenSvcs, err := core.HiddenServices(ctx, tx, svcs)
	if err != nil {
		return nil, err
	}
	out := make([]PlanView, 0, len(plans))
	for _, p := range plans {
		if !hiddenApps[sqlval.Deref(p.ApplicationID)] && !hiddenSvcs[sqlval.Deref(p.ServiceID)] {
			out = append(out, p)
		}
	}
	return out, nil
}

// LoadVisiblePlans è LoadPlans per una persona: senza i piani dell'applicazione riservata che non vede.
func (s *Service) LoadVisiblePlans(ctx context.Context, tx pgx.Tx, where string, args ...any) ([]PlanView, error) {
	plans, err := s.LoadPlans(ctx, tx, where, args...)
	if err != nil {
		return nil, err
	}
	return VisiblePlans(ctx, tx, plans)
}

// VisibleReleases toglie dai rilasci quelli di un'applicazione riservata che chi legge non vede.
func VisibleReleases(ctx context.Context, tx pgx.Tx, rels []vulns.ReleaseView) ([]vulns.ReleaseView, error) {
	apps, svcs := []string{}, []string{}
	for _, r := range rels {
		apps = append(apps, sqlval.Deref(r.ApplicationID))
		svcs = append(svcs, r.ServiceID)
	}
	hiddenApps, err := core.HiddenApps(ctx, tx, apps)
	if err != nil {
		return nil, err
	}
	hiddenSvcs, err := core.HiddenServices(ctx, tx, svcs)
	if err != nil {
		return nil, err
	}
	out := make([]vulns.ReleaseView, 0, len(rels))
	for _, r := range rels {
		if !hiddenApps[sqlval.Deref(r.ApplicationID)] && !hiddenSvcs[r.ServiceID] {
			out = append(out, r)
		}
	}
	return out, nil
}
