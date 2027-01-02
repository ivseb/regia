package posture

import (
	"context"

	"regia/internal/modules/devsecops/internal/posturesql"
	"regia/internal/modules/devsecops/vulns"
)

// closures raccoglie ciò che aspetta la conferma di una seconda persona, dal più grave.
func (b *builder) closures(ctx context.Context) error {
	b.out.Closures = []Closure{}
	pol, err := vulns.LoadVulnPolicy(ctx, b.tx)
	if err != nil {
		return err
	}
	b.out.SecondPerson, b.out.PublicLists = pol.SecondPerson, pol.PublicLists
	statements, err := b.q.UnconfirmedStatements(ctx, posturesql.UnconfirmedStatementsParams{Today: b.s.Today(), Ids: b.sc.ids})
	if err != nil {
		return err
	}
	at := map[string]int{}
	for _, r := range statements {
		app := *b.sc.byID[r.ApplicationID]
		if i, ok := at[r.ID]; ok {
			c := &b.out.Closures[i]
			c.Applications, c.Exploited = append(c.Applications, app), c.Exploited || r.Kev
			continue
		}
		at[r.ID] = len(b.out.Closures)
		c := Closure{ID: r.ID, Kind: vulns.ClosureStatement, Applications: []Application{app}, Problem: r.Cve, Package: r.Package, Justification: r.Justification,
			Note: r.Note, Worst: severities[r.Worst], Exploited: r.Kev, Author: r.Author, ByYou: b.isYou(r.CreatedBy), At: r.CreatedAt}
		c.CanDecide, c.ByAdmin = vulns.MayConfirm(b.actor, r.CreatedBy)
		b.out.Closures = append(b.out.Closures, c)
	}
	positives, err := b.q.UnconfirmedFalsePositives(ctx, b.sc.ids)
	if err != nil {
		return err
	}
	for _, r := range positives {
		c := Closure{ID: r.ID, Kind: vulns.ClosureFalsePositive, Applications: []Application{*b.sc.byID[r.ApplicationID]}, Problem: r.Problem, Package: r.Package,
			Summary: r.Summary, Note: r.Note, Worst: severities[r.Worst], Exploited: r.Kev, Author: r.Author, ByYou: b.isYou(r.RequestedBy), At: r.RequestedAt.Time}
		c.CanDecide, c.ByAdmin = vulns.MayConfirm(b.actor, r.RequestedBy)
		b.out.Closures = append(b.out.Closures, c)
	}
	return nil
}
