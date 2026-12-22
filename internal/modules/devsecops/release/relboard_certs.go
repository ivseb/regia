package release

import (
	"context"
	"net/url"
	"slices"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/releasesql"
	"regia/internal/modules/devsecops/plan"
	"regia/internal/platform/sqlval"
)

func (s *Service) recentCerts(ctx context.Context, tx pgx.Tx, visible map[string]bool, filtered bool) ([]RelCert, error) {
	q := releasesql.New(tx)
	recent, err := q.RecentCertifications(ctx)
	if err != nil {
		return nil, err
	}
	out := []RelCert{}
	pos := map[string]int{}
	ids := []string{}
	for _, r := range recent {
		c := RelCert{Components: []CertedItem{}, Change: r.Number, Title: r.Title, OwnVersion: r.OwnVersion, Version: int(r.Version), At: r.GeneratedAt.UTC(), By: r.DisplayName}
		c.Path = certPath(c.Change) + "?version=" + url.QueryEscape(core.Itoa(c.Version))
		pos[r.CID] = len(out)
		ids = append(ids, r.CID)
		out = append(out, c)
	}
	components, err := q.CertifiedComponents(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, x := range components {
		c := &out[pos[x.ChangeID]]
		c.Components = append(c.Components, CertedItem{Service: x.Name, Version: x.Version})
	}
	// Un change che porta solo rilasci di un'applicazione riservata nascosta non compare: senza componenti
	// visibili sembrerebbe un change certificato prima che la pipeline mandi qualcosa.
	hidden, err := q.HiddenCertChanges(ctx, ids)
	if err != nil {
		return nil, err
	}
	hiddenIDs := map[string]bool{}
	for _, id := range hidden {
		hiddenIDs[id] = true
	}
	for id, i := range pos {
		if hiddenIDs[id] && len(out[i].Components) == 0 {
			out[i].Change = ""
		}
	}
	out = slices.DeleteFunc(out, func(c RelCert) bool {
		if c.Change == "" {
			return true
		}
		seen := slices.ContainsFunc(c.Components, func(i CertedItem) bool { return visible[i.Service] })
		return !seen && (filtered || len(c.Components) > 0)
	})
	slices.SortStableFunc(out, func(a, c RelCert) int { return c.At.Compare(a.At) })
	if len(out) > 50 {
		out = out[:50]
	}
	// Certificato prima che la pipeline mandi qualcosa: valgono le versioni pianificate con quel change.
	if slices.ContainsFunc(out, func(c RelCert) bool { return len(c.Components) == 0 }) {
		plans, err := s.LoadVisiblePlans(ctx, tx, "p.status <> 'cancelled' and p.change_id = any($1::uuid[]) order by ap.title, p.version", ids)
		if err != nil {
			return nil, err
		}
		for i := range out {
			c := &out[i]
			if len(c.Components) > 0 {
				continue
			}
			for _, p := range plans {
				if p.Change == nil || p.Change.Number != c.Change {
					continue
				}
				name := sqlval.Deref(p.Application)
				if name == "" {
					name = sqlval.Deref(p.Space)
				}
				c.Components = append(c.Components, CertedItem{Service: name, Version: p.Version, Planned: true})
			}
		}
	}
	return out, nil
}

// CertifyRelease certifica una versione pubblicata. Se ha un change vale la certificazione del change;
// altrimenti Regia ne tiene uno suo, che non è il change di un altro sistema: serve solo a conservare il documento.
func (s *Service) CertifyRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, releaseID string) (*Certification, error) {
	if !canCertify(actor) {
		return nil, engine.ErrForbidden
	}
	if err := plan.TargetReadable(ctx, tx, releaseID); err != nil {
		return nil, err
	}
	info, err := releasesql.New(tx).CertifyReleaseInfo(ctx, releaseID)
	if err == pgx.ErrNoRows {
		return nil, engine.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	svcID, service, version, number := info.ServiceID, info.Name, info.Version, info.ChangeNumber
	if number == nil {
		n := plan.NormChange(service + "@" + version)
		id, _, err := s.EnsureChange(ctx, tx, actor, n, service+" "+version, nil, core.Settings{})
		if err != nil {
			return nil, err
		}
		if err := releasesql.New(tx).MarkChangeAsVersion(ctx, id); err != nil {
			return nil, err
		}
		if err := releasesql.New(tx).AttachVersionChange(ctx, releasesql.AttachVersionChangeParams{ChangeID: id, ServiceID: svcID, Version: version}); err != nil {
			return nil, err
		}
		number = &n
	}
	return s.GenerateCertification(ctx, tx, actor, *number)
}
