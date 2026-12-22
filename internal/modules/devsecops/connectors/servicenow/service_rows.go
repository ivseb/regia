package servicenow

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/servicenow/internal/servicenowsql"
)

// Conversione delle righe delle integrazioni e contenuto delle voci di registro: stanno qui perché service.go
// non cresca oltre il limite.

func (s *Service) integrationFromRow(r servicenowsql.IntegrationsRow) (*Integration, secrets, error) {
	it := Integration{ID: r.ID, Name: r.Name, Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		Services: ghconn.RepoCounts{Total: int(r.ServicesTotal), Confirmed: int(r.ServicesConfirmed), Suggested: int(r.ServicesSuggested), Ignored: int(r.ServicesIgnored)},
		Records:  RecordCounts{Incidents: int(r.RecordsIncidents), Pending: int(r.RecordsPending), Held: int(r.RecordsHeld), Changes: int(r.RecordsChanges)},
		Sync: SyncState{NextRunAt: r.NextRunAt, Running: r.Running, LastStartedAt: r.LastStartedAt, LastFinishedAt: r.LastFinishedAt,
			LastStatus: r.LastStatus, LastError: r.LastError}}
	sealed := r.SecretEnc
	_ = json.Unmarshal(r.Config, &it.Config)
	if it.Config.Priorities == nil {
		it.Config.Priorities = []int{}
	}
	var sec secrets
	if len(sealed) > 0 {
		plain, err := s.o.Box.Open(sealed, secretContext(it.ID))
		if err != nil {
			return nil, secrets{}, fmt.Errorf("segreti dell'integrazione %s: %w", it.ID, err)
		}
		_ = json.Unmarshal(plain, &sec)
	}
	it.HasPassword, it.HasClientSecret, it.HasWebhookSecret = sec.Password != "", sec.ClientSecret != "", sec.WebhookSecret != ""
	it.WebhookPath = "/api/v1/devsecops/servicenow/webhook/" + it.ID
	return &it, sec, nil
}

// auditConfigPayload è la configurazione senza segreti che finisce nel registro.
type auditConfigPayload struct {
	BaseURL         string `json:"base_url"`
	Auth            string `json:"auth"`
	Username        string `json:"username"`
	ClientID        string `json:"client_id"`
	ServiceClass    string `json:"service_class"`
	ServiceFilter   string `json:"service_filter"`
	CodeField       string `json:"code_field"`
	Priorities      []int  `json:"priorities"`
	DoraMode        string `json:"dora_mode"`
	LookbackDays    int    `json:"lookback_days"`
	IntervalMinutes int    `json:"interval_minutes"`
	PrivateNetwork  bool   `json:"private_network"`
	UseProxy        bool   `json:"use_proxy"`
	Webhook         bool   `json:"webhook"`
	CA              bool   `json:"ca"`
}

// auditUpdatePayload aggiunge alla configurazione ciò che cambia con una modifica.
type auditUpdatePayload struct {
	auditConfigPayload
	Active         bool `json:"active"`
	SecretsChanged bool `json:"secrets_changed"`
}

func auditConfig(c Config, sec secrets) auditConfigPayload {
	return auditConfigPayload{BaseURL: c.BaseURL, Auth: c.Auth, Username: c.Username, ClientID: c.ClientID,
		ServiceClass: c.ServiceClass, ServiceFilter: c.ServiceFilter, CodeField: c.CodeField, Priorities: c.Priorities,
		DoraMode: c.DoraMode, LookbackDays: c.LookbackDays, IntervalMinutes: c.IntervalMinutes,
		PrivateNetwork: c.PrivateNetwork, UseProxy: c.UseProxy, Webhook: sec.WebhookSecret != "", CA: c.CACertificate != ""}
}

// integrationTenant trova il tenant di un'integrazione per il webhook, che arriva senza tenant.
func (s *Service) integrationTenant(ctx context.Context, integrationID string) (*string, error) {
	var tenantID *string
	err := s.o.DB.Global(ctx, func(tx pgx.Tx) error {
		var err error
		tenantID, err = servicenowsql.New(tx).IntegrationTenant(ctx, integrationID)
		return err
	})
	return tenantID, err
}
