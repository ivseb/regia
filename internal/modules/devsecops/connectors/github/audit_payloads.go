package github

import "regia/internal/modules/devsecops/contract"

// Dati che il registro conserva per ogni azione del connettore. I nomi dei campi JSON sono quelli che il
// registro mostra e che i cataloghi i18n leggono: non si cambiano.

// githubConfigAudit è la configurazione di un'integrazione senza segreti. I campi con puntatore compaiono solo
// quando l'azione li aggiunge (salvataggio, creazione dal manifest).
type githubConfigAudit struct {
	BaseURL               string   `json:"base_url"`
	Owners                []string `json:"owners"`
	AuthMode              string   `json:"auth_mode"`
	AppID                 string   `json:"app_id"`
	InstallationID        string   `json:"installation_id"`
	IntervalMinutes       int      `json:"interval_minutes"`
	ProfileID             string   `json:"profile_id"`
	PrivateNetwork        bool     `json:"private_network"`
	Webhook               bool     `json:"webhook"`
	CA                    bool     `json:"ca"`
	ActionsAppID          string   `json:"actions_app_id"`
	ActionsInstallationID string   `json:"actions_installation_id"`
	Active                *bool    `json:"active,omitempty"`
	SecretsChanged        *bool    `json:"secrets_changed,omitempty"`
	Manifest              *bool    `json:"manifest,omitempty"`
}

type adoptionPRAudit struct {
	Repository    string `json:"repository"`
	PullRequest   int    `json:"pull_request"`
	Application   string `json:"application"`
	PolicyVersion int    `json:"policy_version"`
	Files         int    `json:"files"`
}

type sourceChangeAudit struct {
	Role                contract.RepositoryRole `json:"role"`
	DocumentationChecks bool                    `json:"documentation_checks"`
	Source              string                  `json:"source"`
	Branch              string                  `json:"branch"`
	Enabled             bool                    `json:"enabled"`
	Remove              bool                    `json:"remove"`
	Reason              string                  `json:"reason"`
	ReadersChanged      bool                    `json:"readers_changed"`
	ReaderCount         int                     `json:"reader_count"`
}

type appCreatedAudit struct {
	Kind  string `json:"kind"`
	AppID string `json:"app_id"`
	Slug  string `json:"slug"`
}

type appInstalledAudit struct {
	Kind           string `json:"kind"`
	InstallationID string `json:"installation_id"`
}

type actionsAppRemovedAudit struct {
	AppID string `json:"app_id"`
}

type profileCreateAudit struct {
	Key    string `json:"key"`
	Preset string `json:"preset"`
}

type profileUpdateAudit struct {
	Version    int  `json:"version"`
	NewVersion bool `json:"new_version"`
}

type profileDeleteAudit struct {
	Key string `json:"key"`
}

type profileImportAudit struct {
	Key     string `json:"key"`
	Version int    `json:"version"`
	Created bool   `json:"created"`
}

type discoverAudit struct {
	Found   int `json:"found"`
	New     int `json:"new"`
	Missing int `json:"missing"`
}

type repositoryMapAudit struct {
	Repository  string                  `json:"repository"`
	Status      string                  `json:"status"`
	Service     string                  `json:"service"`
	Application *string                 `json:"application"`
	Role        contract.RepositoryRole `json:"role"`
	Reason      string                  `json:"reason"`
}

type connectionTestAudit struct {
	OK bool `json:"ok"`
}

type syncRequestAudit struct {
	Full bool   `json:"full"`
	Run  string `json:"run"`
}

type tagFilterAudit struct {
	Repository string `json:"repository"`
	Pattern    string `json:"pattern"`
	Profile    string `json:"profile"`
	Version    int    `json:"version"`
	Pruned     int    `json:"pruned"`
}

type bareTagsAudit struct {
	Repository string `json:"repository"`
	Enabled    bool   `json:"enabled"`
	Profile    string `json:"profile"`
	Version    int    `json:"version"`
}
