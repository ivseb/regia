package gitea

import (
	"context"
	"errors"
	"net/url"
	"path"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/gitea/giteaapi"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
)

// Operazioni (DevSecOps, passo 4; internal/modules/devsecops/ops.go) su Gitea Actions: lo SHA del
// file del workflow si legge con il token di lettura dell'integrazione; l'avvio
// (workflow_dispatch, Gitea ≥ 1.23) usa solo la credenziale di avvio dell'azione, un token Gitea
// con il permesso di scrittura sul repository, mai quello di lettura. Gitea non ha App: senza il
// token dell'azione non si avvia niente. Il ref e il file vengono dal catalogo di Regia.

// SecretBox è la chiave con cui il connettore cifra i segreti (vale anche per le credenziali di
// avvio delle operazioni quando il connettore GitHub non c'è).
func (s *Service) SecretBox() *secretbox.Box { return s.o.Box }

func (s *Service) opsIntegration(ctx context.Context, tenantID, integrationID string) (*Integration, secrets, error) {
	var it *Integration
	var sec secrets
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, sec, err = s.load(ctx, tx, integrationID)
		return err
	})
	if err != nil {
		return nil, secrets{}, err
	}
	if !it.Active {
		return nil, secrets{}, &Error{Status: 409, Code: "integration.inactive", Msg: "l'integrazione Gitea è spenta"}
	}
	return it, sec, nil
}

// WorkflowFileSHA legge lo SHA del blob del file del workflow nel repository, al ref.
func (s *Service) WorkflowFileSHA(ctx context.Context, tenantID, integrationID, repo, workflow, ref string) (string, error) {
	it, sec, err := s.opsIntegration(ctx, tenantID, integrationID)
	if err != nil {
		return "", err
	}
	cl, err := s.client(it.Config, sec)
	if err != nil {
		return "", err
	}
	return cl.FileSHA(ctx, repo, workflow, ref)
}

var (
	// errNoTrigger: l'azione non ha il suo token (su Gitea non c'è una App che lo sostituisca).
	errNoTrigger = errors.New("manca la credenziale di avvio: su Gitea serve un token con il permesso di scrittura sul repository, da impostare nell'azione")
	// errNoActions: la credenziale di avvio non può avviare i workflow.
	errNoActions = errors.New("la credenziale di avvio non può avviare i workflow: le serve il permesso di scrittura sul repository")
)

// DispatchWorkflow avvia il workflow con la credenziale di avvio e restituisce il link alle
// esecuzioni del workflow (Gitea non dice quale esecuzione ha creato).
func (s *Service) DispatchWorkflow(ctx context.Context, tenantID, integrationID, repo, workflow, ref, token string, inputs map[string]string) (string, error) {
	if strings.TrimSpace(token) == "" {
		return "", errNoTrigger
	}
	it, _, err := s.opsIntegration(ctx, tenantID, integrationID)
	if err != nil {
		return "", err
	}
	cl, err := s.client(it.Config, secrets{Token: token})
	if err != nil {
		return "", err
	}
	if err := cl.DispatchWorkflow(ctx, repo, workflow, ref, inputs); err != nil {
		if giteaapi.IsNoWrite(err) {
			return "", errNoActions
		}
		return "", err
	}
	return runsURL(it.Config.BaseURL, repo, workflow), nil
}

// runsURL è la pagina delle esecuzioni del workflow: l'indirizzo web dell'istanza è quello
// dell'API senza /api/v1 (https://gitea.azienda.it/api/v1 → https://gitea.azienda.it).
func runsURL(apiBase, repo, workflow string) string {
	u, err := url.Parse(strings.TrimRight(apiBase, "/"))
	if err != nil || u.Host == "" {
		return ""
	}
	u.Path = strings.TrimSuffix(u.Path, "/api/v1")
	u.RawQuery, u.Fragment = "", ""
	return strings.TrimRight(u.String(), "/") + "/" + strings.Trim(repo, "/") + "/actions?workflow=" + url.QueryEscape(path.Base(workflow))
}
