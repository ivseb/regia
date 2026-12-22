package remedy

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/devboard"
	"regia/internal/modules/devsecops/internal/remedysql"
)

// Aggiornamenti delle dipendenze letti dai connettori (GitHub, Gitea): le pull request aperte
// dai robot (renovate[bot], dependabot[bot] e gli autori in più configurati) arrivano con lo
// stesso modello e gli stessi controlli dell'invio del CI (PushDependencyUpdates), senza job
// nella pipeline. Differenza: il connettore manda un elenco completo per motore, e chiude solo
// gli aggiornamenti dello stesso motore; quelli mandati dal CI con un altro motore restano.

// IngestDependencyUpdates salva l'elenco degli aggiornamenti aperti di un motore per un servizio.
// Un elenco vuoto chiude gli aperti di quel motore; se non ce ne sono, non scrive niente (né il
// registro): un connettore che non trova pull request dei robot non lascia tracce.
func (s *Service) IngestDependencyUpdates(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.DependencyUpdates) error {
	eng := strings.ToLower(strings.TrimSpace(in.Engine))
	if eng == "" {
		eng = contract.EngineRenovate
	}
	if len(in.Updates) == 0 {
		name := core.Clip(in.Service.Name, 200)
		if name == "" {
			name = core.Clip(in.Service.Repository, 200)
		}
		open, err := remedysql.New(tx).HasOpenEngineUpdates(ctx, remedysql.HasOpenEngineUpdatesParams{Name: name, Engine: eng})
		if err != nil {
			return err
		}
		if !open {
			return nil
		}
	}
	push := DependencyUpdatesInput{Service: in.Service, Engine: eng, Updates: make([]DependencyUpdateInput, 0, len(in.Updates))}
	for _, u := range in.Updates {
		x := DependencyUpdateInput{Ref: u.Ref, Title: u.Title, URL: u.URL, UpdateType: u.UpdateType, State: u.State, OpenedAt: u.OpenedAt, Automerge: u.Automerge,
			Packages: make([]devboard.DepPackage, 0, len(u.Packages))}
		if u.Impact != nil {
			x.Impact = &devboard.UpdateImpact{Closes: devboard.SevSplit(u.Impact.Closes), Adds: devboard.SevSplit(u.Impact.Adds), Remains: devboard.SevSplit(u.Impact.Remains),
				Target: u.Impact.Target, AnalyzedAt: u.Impact.AnalyzedAt}
		}
		for _, p := range u.Packages {
			x.Packages = append(x.Packages, devboard.DepPackage{Name: p.Name, From: p.From, To: p.To, DepType: p.DepType})
		}
		push.Updates = append(push.Updates, x)
	}
	_, err := s.pushDependencyUpdates(ctx, tx, actor, push, true)
	return err
}
