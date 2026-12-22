package gitlab

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/gitlab/internal/gitlabsql"
)

// Conversione delle righe delle integrazioni e contenuto delle voci di registro: stanno qui perché service.go
// non cresca oltre il limite.

func (s *Service) integrationFromRow(r gitlabsql.IntegrationsRow) (*Integration, secrets, error) {
	it := Integration{ID: r.ID, Name: r.Name, Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, ProfileName: r.ProfileName,
		Projects: ghconn.RepoCounts{Total: int(r.ProjectsTotal), Confirmed: int(r.ProjectsConfirmed), Suggested: int(r.ProjectsSuggested), Ignored: int(r.ProjectsIgnored)},
		Sync: SyncState{NextRunAt: r.NextRunAt, Running: r.Running, LastStartedAt: r.LastStartedAt, LastFinishedAt: r.LastFinishedAt,
			LastStatus: r.LastStatus, LastError: r.LastError}}
	if r.ProfileVersion != nil {
		v := int(*r.ProfileVersion)
		it.ProfileVersion = &v
	}
	sealed, rate := r.SecretEnc, r.RateLimit
	_ = json.Unmarshal(r.Config, &it.Config)
	if len(rate) > 0 {
		var rl ghapi.RateLimit
		if json.Unmarshal(rate, &rl) == nil {
			it.Sync.RateLimit = &rl
		}
	}
	var sec secrets
	if len(sealed) > 0 {
		plain, err := s.o.Box.Open(sealed, secretContext(it.ID))
		if err != nil {
			return nil, secrets{}, fmt.Errorf("segreti dell'integrazione %s: %w", it.ID, err)
		}
		_ = json.Unmarshal(plain, &sec)
	}
	it.HasToken, it.HasWebhookSecret = sec.Token != "", sec.WebhookSecret != ""
	it.WebhookPath = "/api/v1/devsecops/gitlab/webhook/" + it.ID
	return &it, sec, nil
}

// auditConfigPayload è la configurazione senza segreti che finisce nel registro.
type auditConfigPayload struct {
	BaseURL         string   `json:"base_url"`
	Groups          []string `json:"groups"`
	Projects        []string `json:"projects"`
	IntervalMinutes int      `json:"interval_minutes"`
	ProfileID       string   `json:"profile_id"`
	PrivateNetwork  bool     `json:"private_network"`
	Webhook         bool     `json:"webhook"`
	CA              bool     `json:"ca"`
}

// auditUpdatePayload aggiunge alla configurazione ciò che cambia con una modifica.
type auditUpdatePayload struct {
	auditConfigPayload
	Active         bool `json:"active"`
	SecretsChanged bool `json:"secrets_changed"`
}

func auditConfig(c Config, sec secrets) auditConfigPayload {
	return auditConfigPayload{BaseURL: c.BaseURL, Groups: c.Groups, Projects: c.Projects, IntervalMinutes: c.IntervalMinutes,
		ProfileID: c.ProfileID, PrivateNetwork: c.PrivateNetwork, Webhook: sec.WebhookSecret != "", CA: c.CACertificate != ""}
}

// integrationTenant trova il tenant di un'integrazione per il webhook, che arriva senza tenant.
func (s *Service) integrationTenant(ctx context.Context, integrationID string) (*string, error) {
	var tenantID *string
	err := s.o.DB.Global(ctx, func(tx pgx.Tx) error {
		var err error
		tenantID, err = gitlabsql.New(tx).IntegrationTenant(ctx, integrationID)
		return err
	})
	return tenantID, err
}
