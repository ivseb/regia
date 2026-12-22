package gitea

// configAudit è la configurazione registrata nel registro: mai segreti, solo la presenza del webhook e del certificato.
type configAudit struct {
	BaseURL         string   `json:"base_url"`
	Owners          []string `json:"owners"`
	Repositories    []string `json:"repositories"`
	IntervalMinutes int      `json:"interval_minutes"`
	ProfileID       string   `json:"profile_id"`
	PrivateNetwork  bool     `json:"private_network"`
	Webhook         bool     `json:"webhook"`
	CA              bool     `json:"ca"`
}

// updateAudit è la configurazione registrata alla modifica, con ciò che la modifica ha fatto.
type updateAudit struct {
	configAudit
	Active         bool `json:"active"`
	SecretsChanged bool `json:"secrets_changed"`
}

type testAudit struct {
	OK bool `json:"ok"`
}

type syncAudit struct {
	Full bool   `json:"full"`
	Run  string `json:"run"`
}

type discoverAudit struct {
	Found   int `json:"found"`
	New     int `json:"new"`
	Missing int `json:"missing"`
}

type repoMapAudit struct {
	Repo        string  `json:"repo"`
	Status      string  `json:"status"`
	Service     string  `json:"service"`
	Application *string `json:"application"`
}
