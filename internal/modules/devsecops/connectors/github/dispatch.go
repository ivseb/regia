package github

import (
	"context"
	"errors"
	"net/url"
	"path"
	"strings"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
)

// Operazioni (DevSecOps, passo 4; internal/modules/devsecops/ops.go): lo SHA del file del
// workflow si legge con la credenziale di lettura dell'integrazione; l'avvio usa solo una
// credenziale di avvio, mai quella di lettura: il token dell'azione (permesso «Actions» in
// scrittura) oppure, se l'azione non ne ha uno, la GitHub App «Regia (azioni)»
// dell'integrazione (manifest.go). Il ref e il file vengono dal catalogo di Regia, non dalla
// richiesta.

// SecretBox è la chiave con cui il connettore cifra i segreti (vale anche per le credenziali di
// avvio delle operazioni).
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
		return nil, secrets{}, &Error{Status: 409, Code: "integration.inactive", Msg: "l'integrazione GitHub è spenta"}
	}
	return it, sec, nil
}

// WorkflowFileSHA legge lo SHA del blob del file del workflow nel repository, al ref.
func (s *Service) WorkflowFileSHA(ctx context.Context, tenantID, integrationID, repo, workflow, ref string) (string, error) {
	it, sec, err := s.opsIntegration(ctx, tenantID, integrationID)
	if err != nil {
		return "", err
	}
	cl, err := s.client(it.ID, it.Config, sec)
	if err != nil {
		return "", err
	}
	return cl.FileSHA(ctx, repo, workflow, ref)
}

// errNoActions: la credenziale di avvio non può avviare i workflow.
var errNoActions = errors.New("la credenziale di avvio non può avviare i workflow: le serve il permesso «Actions» in scrittura sul repository")

// errNoActionsApp: la App «azioni» non è installata sul repository o non ha il permesso.
var errNoActionsApp = errors.New("la App «Regia (azioni)» non può avviare il workflow: installala su questo repository, con «Actions» in scrittura")

// DispatchWorkflow avvia il workflow con la credenziale di avvio (token vuoto: la App «azioni»
// dell'integrazione) e restituisce il link alle esecuzioni del workflow (GitHub non dice quale
// esecuzione ha creato).
func (s *Service) DispatchWorkflow(ctx context.Context, tenantID, integrationID, repo, workflow, ref, token string, inputs map[string]string) (string, error) {
	it, sec, err := s.opsIntegration(ctx, tenantID, integrationID)
	if err != nil {
		return "", err
	}
	var cl *ghapi.Client
	noWrite := errNoActions
	switch {
	case strings.TrimSpace(token) != "":
		cfg := it.Config
		cfg.AuthMode = "token"
		cl, err = s.client("ops:"+it.ID, cfg, secrets{Token: token})
	case it.Config.ActionsReady():
		cl, err = s.actionsClient(it, sec)
		noWrite = errNoActionsApp
	default:
		return "", errors.New("manca la credenziale di avvio: un token dell'azione o la App «Regia (azioni)» installata")
	}
	if err != nil {
		return "", err
	}
	if err := cl.DispatchWorkflow(ctx, repo, workflow, ref, inputs); err != nil {
		if ghapi.IsNoWrite(err) || (ghapi.IsNotFound(err) && token == "") {
			return "", noWrite
		}
		return "", err
	}
	return runsURL(it.Config.BaseURL, repo, workflow), nil
}

// runsURL è la pagina delle esecuzioni del workflow: da api.github.com a github.com, da
// https://ghe.azienda.it/api/v3 a https://ghe.azienda.it.
func runsURL(apiBase, repo, workflow string) string {
	u, err := url.Parse(strings.TrimRight(apiBase, "/"))
	if err != nil || u.Host == "" {
		return ""
	}
	if strings.EqualFold(u.Host, "api.github.com") {
		u.Host = "github.com"
	}
	u.Path = strings.TrimSuffix(u.Path, "/api/v3")
	u.RawQuery, u.Fragment = "", ""
	return strings.TrimRight(u.String(), "/") + "/" + strings.Trim(repo, "/") + "/actions/workflows/" + url.PathEscape(path.Base(workflow))
}
