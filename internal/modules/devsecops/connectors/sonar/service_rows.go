package sonar

import (
	"encoding/json"
	"fmt"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/sonar/internal/sonarsql"
)

// Conversione delle righe delle integrazioni e contenuto delle voci di registro: stanno qui perché service.go
// non cresca oltre il limite.

func (s *Service) integrationFromRow(r sonarsql.IntegrationsRow) (*Integration, secrets, error) {
	it := Integration{ID: r.ID, Name: r.Name, Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		Projects: ghconn.RepoCounts{Total: int(r.ProjectsTotal), Confirmed: int(r.ProjectsConfirmed), Suggested: int(r.ProjectsSuggested), Ignored: int(r.ProjectsIgnored)},
		Records:  RecordCounts{Read: int(r.RecordsRead), Failing: int(r.RecordsFailing)},
		Sync: SyncState{NextRunAt: r.NextRunAt, Running: r.Running, LastStartedAt: r.LastStartedAt, LastFinishedAt: r.LastFinishedAt,
			LastStatus: r.LastStatus, LastError: r.LastError}}
	_ = json.Unmarshal(r.Config, &it.Config)
	if it.Config.ProjectKeys == nil {
		it.Config.ProjectKeys = []string{}
	}
	var sec secrets
	if len(r.SecretEnc) > 0 {
		plain, err := s.o.Box.Open(r.SecretEnc, secretContext(it.ID))
		if err != nil {
			return nil, secrets{}, fmt.Errorf("segreti dell'integrazione %s: %w", it.ID, err)
		}
		_ = json.Unmarshal(plain, &sec)
	}
	it.HasToken = sec.Token != ""
	return &it, sec, nil
}

// auditConfigPayload è la configurazione senza segreti che finisce nel registro.
type auditConfigPayload struct {
	BaseURL         string `json:"base_url"`
	Cloud           bool   `json:"cloud"`
	Organization    string `json:"organization"`
	ProjectKeys     int    `json:"project_keys"`
	Branch          string `json:"branch"`
	IntervalMinutes int    `json:"interval_minutes"`
	PrivateNetwork  bool   `json:"private_network"`
	UseProxy        bool   `json:"use_proxy"`
	CA              bool   `json:"ca"`
}

// auditUpdatePayload aggiunge alla configurazione ciò che cambia con una modifica.
type auditUpdatePayload struct {
	auditConfigPayload
	Active        bool `json:"active"`
	TokenChanged  bool `json:"token_changed"`
	ReadingsReset bool `json:"readings_reset"`
}

func auditConfig(c Config) auditConfigPayload {
	return auditConfigPayload{BaseURL: c.BaseURL, Cloud: c.Cloud, Organization: c.Organization, ProjectKeys: len(c.ProjectKeys),
		Branch: c.Branch, IntervalMinutes: c.IntervalMinutes, PrivateNetwork: c.PrivateNetwork, UseProxy: c.UseProxy,
		CA: c.CACertificate != ""}
}
