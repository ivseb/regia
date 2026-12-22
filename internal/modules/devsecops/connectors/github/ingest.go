package github

import (
	"context"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
)

// DiscardIngestor non salva niente: si usa finché il modulo devsecops non fornisce
// l'archiviazione. La sincronizzazione gira lo stesso (cursori, stato, anteprima) e
// l'interfaccia avvisa che i dati letti non vengono conservati.
type DiscardIngestor struct{}

// IngestCheckRun scarta l'esito del controllo e non fallisce mai.
func (DiscardIngestor) IngestCheckRun(context.Context, pgx.Tx, engine.Actor, contract.CheckRun) error {
	return nil
}

// IngestRelease scarta il rilascio e non fallisce mai.
func (DiscardIngestor) IngestRelease(context.Context, pgx.Tx, engine.Actor, contract.Release) error {
	return nil
}

// IngestDeployment scarta l'installazione e non fallisce mai.
func (DiscardIngestor) IngestDeployment(context.Context, pgx.Tx, engine.Actor, contract.Deployment) error {
	return nil
}

// IngestSBOM scarta la distinta dei componenti e non fallisce mai.
func (DiscardIngestor) IngestSBOM(context.Context, pgx.Tx, engine.Actor, contract.SBOM) error {
	return nil
}

// IngestVulnReport scarta il rapporto di vulnerabilità e non fallisce mai.
func (DiscardIngestor) IngestVulnReport(context.Context, pgx.Tx, engine.Actor, contract.VulnReport) error {
	return nil
}
