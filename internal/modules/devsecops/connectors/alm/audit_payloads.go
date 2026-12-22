package alm

// configAudit è la configurazione registrata nel registro: mai segreti, e il certificato solo come presenza.
type configAudit struct {
	BaseURL         string   `json:"base_url"`
	Auth            string   `json:"auth"`
	Username        string   `json:"username"`
	ClientID        string   `json:"client_id"`
	Projects        []string `json:"projects"`
	ChangeSource    string   `json:"change_source"`
	ChangeField     string   `json:"change_field"`
	ChangePattern   string   `json:"change_pattern"`
	AppSource       string   `json:"app_source"`
	AppField        string   `json:"app_field"`
	DefectClosed    []string `json:"defect_closed"`
	KeepTester      bool     `json:"keep_tester"`
	Timezone        string   `json:"timezone"`
	LookbackDays    int      `json:"lookback_days"`
	IntervalMinutes int      `json:"interval_minutes"`
	PrivateNetwork  bool     `json:"private_network"`
	UseProxy        bool     `json:"use_proxy"`
	CA              bool     `json:"ca"`
}

// updateAudit è la configurazione registrata alla modifica, con ciò che la modifica ha fatto.
type updateAudit struct {
	configAudit
	Active         bool `json:"active"`
	SecretsChanged bool `json:"secrets_changed"`
	CursorsReset   bool `json:"cursors_reset"`
}

type testAudit struct {
	OK     bool   `json:"ok"`
	Method string `json:"method"`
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

type unitMapAudit struct {
	Unit        string  `json:"unit"`
	Kind        string  `json:"kind"`
	Status      string  `json:"status"`
	Application *string `json:"application"`
}
