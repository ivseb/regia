package finance

import (
	"context"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/rbac"
	"regia/internal/platform/sqlval"
)

// startOrgChange controlla che la persona gestisca l'organigramma (chi amministra o il gestore dell'area Organizzazione)
// e restituisce il controllo da fare a modifica scritta. L'organigramma decide anche i permessi: chi guida un'unità ne
// modifica gli elementi, chi sta in una ne riceve il ruolo. Perciò chi non amministra non può uscirne con più accessi di
// prima, qualunque strada prenda (nominarsi responsabile, iscriversi, spostare un'unità sotto la sua, importare un file).
func (s *Service) startOrgChange(ctx context.Context, tx pgx.Tx, a engine.Actor) (check func() error, err error) {
	if a.Has(rbac.TenantAdmin) {
		return func() error { return nil }, nil
	}
	if ok, err := engine.CanConfigure(ctx, tx, a, engine.AreaOrganization, "", ""); err != nil {
		return nil, err
	} else if !ok {
		return nil, engine.ErrForbidden
	}
	q := structuresql.New(tx)
	before, err := q.UnitReach(ctx, a.MemberID)
	if err != nil {
		return nil, err
	}
	had := map[string]bool{}
	for _, r := range before {
		had[sqlval.Deref(r)] = true
	}
	ids, err := q.AllUnitIDs(ctx)
	if err != nil {
		return nil, err
	}
	return func() error {
		after, err := q.NewUnitReach(ctx, structuresql.NewUnitReachParams{MemberID: a.MemberID, Units: ids})
		if err != nil {
			return err
		}
		for _, r := range after {
			if !had[sqlval.Deref(r)] {
				return engine.InvalidCode("validation.finance.org_own_access", "manager_id", "questa modifica darebbe a te più accessi di quelli che hai: la può fare solo chi amministra l'organizzazione")
			}
		}
		return nil
	}, nil
}

// checkUnitAccess: chi vede gli elementi di un'unità e quale ruolo riceve chi ci sta sono regole d'accesso, non di
// struttura: le cambia solo chi amministra.
func checkUnitAccess(a engine.Actor, in OrgUnitInput) error {
	if (in.Visibility != nil || in.MemberRoleID != nil) && !a.Has(rbac.TenantAdmin) {
		return engine.ErrForbidden
	}
	return nil
}
