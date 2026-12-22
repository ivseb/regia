package devsecops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/internal/remedysql"
	"regia/internal/platform/sqlval"
)

// Rilettura automatica della configurazione di Renovate: i connettori (GitHub, Gitea) rileggono
// il file dal ramo principale quando il ramo cambia e lo consegnano qui, insieme alle pull
// request aperte del repository. Così, unita la pull request proposta da Regia, la scheda del
// servizio dice «usa la configurazione di Regia» senza che nessuno debba premere «Rileggi».

var _ contract.RenovateConfigIngestor = (*Service)(nil)

// IngestRenovateConfig salva il file letto per un servizio già noto (un repository senza
// servizio non ne crea uno) e chiude le proposte di Regia che non sono più aperte.
func (s *Service) IngestRenovateConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.RenovateConfigRead) error {
	name := Clip(in.Service.Name, 200)
	if name == "" {
		name = Clip(in.Service.Repository, 200)
	}
	q := remedysql.New(tx)
	id, err := q.ServiceIDByName(ctx, name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case in.File == nil:
	case in.File.Found:
		err = s.SaveRepoConfig(ctx, tx, id, in.File.Path, in.File.Content, "connector")
	default:
		err = s.RepoConfigMissing(ctx, tx, id, "connector")
	}
	if err != nil {
		return err
	}
	if in.OpenPulls == nil || in.At.IsZero() {
		return nil
	}
	open := make([]int32, len(in.OpenPulls))
	for i, n := range in.OpenPulls {
		if open[i], err = sqlval.Int32(n); err != nil {
			return err
		}
	}
	at := s.NowUTC()
	return q.CloseVanishedProposals(ctx, remedysql.CloseVanishedProposalsParams{ServiceID: id, OpenNumbers: open, At: &at, Before: in.At})
}
