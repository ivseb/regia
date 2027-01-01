// Package unitcontents dice che cosa contiene un'unità dell'organigramma, da leggere prima di archiviarla.
package unitcontents

import (
	"context"
	"errors"

	pgx "github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/finance/internal/structuresql"
	"regia/internal/platform/rbac"
)

// Budget sono i soldi di un'unità in un periodo non chiuso.
type Budget struct {
	Period      string `json:"period"`
	AmountCents int64  `json:"amount_cents"`
}

// Contents è ciò che un'unità ha dentro: si mostra prima di archiviarla.
type Contents struct {
	// Children sono le unità attive che stanno sotto: finché ci sono, l'unità non si archivia.
	Children []string `json:"children"`
	OpenWork int      `json:"open_work"`
	// Budgets è vuoto anche per chi non legge i dati finanziari.
	Budgets []Budget `json:"budgets"`
}

// Load dice che cosa contiene un'unità; lo legge chi può archiviarla.
func Load(ctx context.Context, tx pgx.Tx, a engine.Actor, id string) (*Contents, error) {
	if !a.Has(rbac.TenantAdmin) {
		if ok, err := engine.CanConfigure(ctx, tx, a, engine.AreaOrganization, "", ""); err != nil {
			return nil, err
		} else if !ok {
			return nil, engine.ErrForbidden
		}
	}
	if !engine.IsUUID(id) {
		return nil, engine.ErrNotFound
	}
	q := structuresql.New(tx)
	if _, err := q.UnitKind(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return nil, engine.ErrNotFound
	} else if err != nil {
		return nil, err
	}
	out := &Contents{Children: []string{}, Budgets: []Budget{}}
	children, err := q.ActiveChildNames(ctx, id)
	if err != nil {
		return nil, err
	}
	out.Children = append(out.Children, children...)
	work, err := q.UnitOpenWork(ctx, id)
	if err != nil {
		return nil, err
	}
	out.OpenWork = int(work)
	if !a.Has(rbac.FinanceRead) {
		return out, nil
	}
	budgets, err := q.UnitOpenBudgets(ctx, id)
	if err != nil {
		return nil, err
	}
	for _, b := range budgets {
		out.Budgets = append(out.Budgets, Budget{Period: b.Period, AmountCents: b.AmountCents})
	}
	return out, nil
}
