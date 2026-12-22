package pipeline

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/devsecops/core"
	"regia/internal/modules/devsecops/internal/pipelinesql"
	"regia/internal/modules/devsecops/vulns"
)

// Push*: i metodi di Ingestor con il riepilogo dell'invio, per l'API di push.

// PushCheckRun è l'ingresso dell'API di invio per gli esiti dei controlli di una pipeline.
func (s *Service) PushCheckRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, c contract.CheckRun) (*vulns.Receipt, error) {
	return s.ReceiveCheckRun(ctx, tx, actor, c)
}

// PushRelease è l'ingresso dell'API di invio per un rilascio pubblicato o installato.
func (s *Service) PushRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, r contract.Release) (*vulns.Receipt, error) {
	return s.ReceiveRelease(ctx, tx, actor, r)
}

// PushDeployment è l'ingresso dell'API di invio per l'esito di un deploy.
func (s *Service) PushDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, d contract.Deployment) (*vulns.Receipt, error) {
	return s.ReceiveDeployment(ctx, tx, actor, d)
}

// PushSBOM è l'ingresso dell'API di invio per la SBOM di una versione.
func (s *Service) PushSBOM(ctx context.Context, tx pgx.Tx, actor engine.Actor, b contract.SBOM) (*vulns.Receipt, error) {
	return s.ReceiveSBOM(ctx, tx, actor, b)
}

// PushVulnReport è l'ingresso dell'API di invio per il report di vulnerabilità di una versione.
func (s *Service) PushVulnReport(ctx context.Context, tx pgx.Tx, actor engine.Actor, v contract.VulnReport) (*vulns.Receipt, error) {
	return s.ReceiveVulnReport(ctx, tx, actor, v)
}

// maxPushCommits è il numero massimo di commit in un invio.
const maxPushCommits = 1000

// PushCommits salva i commit inviati da una pipeline senza connettore (Jenkins, Azure DevOps,
// Bitbucket…): gli stessi collegamenti commit → elemento dei connettori GitHub e Gitea, con la
// chiusura con le parole chiave. Il servizio deve essere già registrato (rilascio, controlli o
// POST /services): un commit di un servizio sconosciuto non si può legare a niente.
func (s *Service) PushCommits(ctx context.Context, tx pgx.Tx, actor engine.Actor, svc contract.Service, commits []contract.Commit) (*vulns.Receipt, error) {
	name := strings.TrimSpace(svc.Name)
	if name == "" {
		return nil, engine.InvalidValue("service", "serve il nome del servizio")
	}
	if len(commits) == 0 {
		return nil, engine.InvalidValue("commits", "serve almeno un commit")
	}
	if len(commits) > maxPushCommits {
		return nil, engine.InvalidValue("commits", "al massimo %d commit per invio", maxPushCommits)
	}
	for i, c := range commits {
		if strings.TrimSpace(c.SHA) == "" || c.At.IsZero() {
			return nil, engine.InvalidValue("commits", "commit %d: servono sha e at", i+1)
		}
		if len(c.Files) > contract.MaxCommitFiles {
			return nil, engine.InvalidValue("commits", "commit %d: al massimo %d file cambiati", i+1, contract.MaxCommitFiles)
		}
		for _, f := range c.Files {
			if strings.TrimSpace(f.Path) == "" || (f.Additions != nil && *f.Additions < 0) || (f.Deletions != nil && *f.Deletions < 0) {
				return nil, engine.InvalidValue("commits", "commit %d: ogni file vuole il percorso e righe non negative", i+1)
			}
		}
	}
	serviceID, err := pipelinesql.New(tx).ServiceIDByName(ctx, core.Clip(name, 200))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, engine.InvalidValue("service", "servizio %q sconosciuto: registralo prima (POST /api/v1/devsecops/services)", name)
		}
		return nil, err
	}
	for i := range commits {
		if commits[i].Source != "pull_request" {
			commits[i].Source = "commit"
		}
	}
	svc.Name = name
	n, err := s.IngestCommits(ctx, tx, actor, svc, commits)
	if err != nil {
		return nil, err
	}
	return &vulns.Receipt{Kind: "commits", ID: serviceID, Service: name, ServiceID: serviceID, Created: n > 0, Changed: n > 0,
		Summary: fmt.Sprintf("%d commit ricevuti, %d collegamenti nuovi agli elementi", len(commits), n)}, nil
}
