package devsecops

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
)

// Aggiornamenti delle dipendenze letti dai connettori (GitHub, Gitea): le pull request aperte
// dai robot (renovate[bot], dependabot[bot] e gli autori in più configurati) arrivano con lo
// stesso modello e gli stessi controlli dell'invio del CI (PushDependencyUpdates), senza job
// nella pipeline. Differenza: il connettore manda un elenco completo per motore, e chiude solo
// gli aggiornamenti dello stesso motore; quelli mandati dal CI con un altro motore restano.

var _ contract.DependencyUpdateIngestor = (*Service)(nil)

// IngestDependencyUpdates salva l'elenco degli aggiornamenti aperti di un motore per un servizio.
// Un elenco vuoto chiude gli aperti di quel motore; se non ce ne sono, non scrive niente (né il
// registro): un connettore che non trova pull request dei robot non lascia tracce.
func (s *Service) IngestDependencyUpdates(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.DependencyUpdates) error {
	eng := strings.ToLower(strings.TrimSpace(in.Engine))
	if eng == "" {
		eng = contract.EngineRenovate
	}
	if len(in.Updates) == 0 {
		name := clip(in.Service.Name, 200)
		if name == "" {
			name = clip(in.Service.Repository, 200)
		}
		var open bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from dependency_updates u join services sv on sv.tenant_id = u.tenant_id and sv.id = u.service_id
			where lower(sv.name) = lower($1) and u.engine = $2 and u.closed_at is null)`, name, eng).Scan(&open); err != nil {
			return err
		}
		if !open {
			return nil
		}
	}
	push := DependencyUpdatesInput{Service: in.Service, Engine: eng, Updates: make([]DependencyUpdateInput, 0, len(in.Updates))}
	for _, u := range in.Updates {
		x := DependencyUpdateInput{Ref: u.Ref, Title: u.Title, URL: u.URL, UpdateType: u.UpdateType, State: u.State, OpenedAt: u.OpenedAt, Automerge: u.Automerge,
			Packages: make([]DepPackage, 0, len(u.Packages))}
		if u.Impact != nil {
			x.Impact = &UpdateImpact{Closes: SevSplit(u.Impact.Closes), Adds: SevSplit(u.Impact.Adds), Remains: SevSplit(u.Impact.Remains),
				Target: u.Impact.Target, AnalyzedAt: u.Impact.AnalyzedAt}
		}
		for _, p := range u.Packages {
			x.Packages = append(x.Packages, DepPackage{Name: p.Name, From: p.From, To: p.To, DepType: p.DepType})
		}
		push.Updates = append(push.Updates, x)
	}
	_, err := s.pushDependencyUpdates(ctx, tx, actor, push, true)
	return err
}
