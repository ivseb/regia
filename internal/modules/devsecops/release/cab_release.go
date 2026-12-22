package release

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/internal/releasesql"
)

// CABRelease confronta la stessa versione e lo stesso servizio nel medesimo
// ambiente. Un artefatto cambiato richiede nuove prove, anche a parità di tag.
type CABRelease struct {
	Tests            int                  `json:"tests"`
	Passed           int                  `json:"passed"`
	Acceptance       int                  `json:"acceptance"`
	Signed           int                  `json:"signed"`
	Attested         int                  `json:"attested"`
	ID               string               `json:"id"`
	Service          string               `json:"service"`
	Version          string               `json:"version"`
	Environment      string               `json:"environment"`
	Current          string               `json:"current"`
	Replaced         bool                 `json:"replaced"`
	Digest           string               `json:"digest"`
	Commit           string               `json:"commit"`
	Scope            string               `json:"scope"`
	Planned          bool                 `json:"planned"`
	Proofs           ArtifactProofSummary `json:"proofs"`
	serviceID, appID string
}

// CABReleases elenca i rilasci collegati a un change con il riepilogo delle prove. Salta quelli di
// applicazioni che chi legge non può vedere.
func (s *Service) CABReleases(ctx context.Context, tx pgx.Tx, a engine.Actor, changeID string) ([]CABRelease, error) {
	rows, err := releasesql.New(tx).CabReleases(ctx, changeID)
	if err != nil {
		return nil, err
	}
	items := make([]CABRelease, len(rows))
	for i, r := range rows {
		items[i] = CABRelease{ID: r.ID, serviceID: r.ServiceID, appID: r.ApplicationID, Service: r.Name, Version: r.Version, Environment: r.Env, Digest: r.Digest, Commit: r.Sha,
			Planned: r.Planned, Current: r.Current, Replaced: r.Replaced, Scope: r.Scope, Tests: int(r.Tests), Passed: int(r.Passed), Acceptance: int(r.Acceptance),
			Signed: int(r.Signed), Attested: int(r.Attested)}
	}
	out := []CABRelease{}
	for _, x := range items {
		if x.appID != "" {
			ok, err := s.Eng.CanRead(ctx, tx, a, x.appID)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
		}
		if x.serviceID != "" && !x.Planned {
			if x.Proofs, err = s.ArtifactSummary(ctx, tx, x.serviceID, x.Version, x.Digest, x.Commit); err != nil {
				return nil, err
			}
		}
		out = append(out, x)
	}
	return out, nil
}
