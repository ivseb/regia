package devsecops

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
)

// Rilettura automatica della configurazione di Renovate: i connettori (GitHub, Gitea) rileggono
// il file dal ramo principale quando il ramo cambia e lo consegnano qui, insieme alle pull
// request aperte del repository. Così, unita la pull request proposta da Regia, la scheda del
// servizio dice «usa la configurazione di Regia» senza che nessuno debba premere «Rileggi».

var _ contract.RenovateConfigIngestor = (*Service)(nil)

// IngestRenovateConfig salva il file letto per un servizio già noto (un repository senza
// servizio non ne crea uno) e chiude le proposte di Regia che non sono più aperte.
func (s *Service) IngestRenovateConfig(ctx context.Context, tx pgx.Tx, actor engine.Actor, in contract.RenovateConfigRead) error {
	name := clip(in.Service.Name, 200)
	if name == "" {
		name = clip(in.Service.Repository, 200)
	}
	var id string
	err := tx.QueryRow(ctx, "select id::text from services where lower(name) = lower($1)", name).Scan(&id)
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
	_, err = tx.Exec(ctx, `update renovate_proposals set closed_at = $3 where service_id = $1 and closed_at is null and pr_number is not null
		and not (pr_number = any($2::int[])) and created_at < $4`, id, in.OpenPulls, s.now(), in.At)
	return err
}
