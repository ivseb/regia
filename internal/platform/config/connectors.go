package config

// Connectors raccoglie le opzioni di rete dei connettori e degli strumenti che escono dall'istanza: proxy, accesso alla rete interna per integrazioni, webhook e importazioni.
type Connectors struct {
	AllowPrivate        bool   `env:"REGIA_CONNECTOR_ALLOW_PRIVATE" area:"Connettori" desc:"Consente di abilitare la rete interna sulle singole integrazioni DevSecOps."`
	Proxy               string `env:"REGIA_CONNECTOR_PROXY" area:"Connettori" secret:"true" desc:"Proxy HTTP o HTTPS in uscita, eventualmente con credenziali. Vale anche per gli avvisi del browser."`
	WebhookAllowPrivate bool   `env:"REGIA_WEBHOOK_ALLOW_PRIVATE" area:"Connettori" desc:"Consente ai webhook di raggiungere reti interne e indirizzi HTTP. Implicito in sviluppo."`
	ExploitedURL        string `env:"REGIA_EXPLOITED_LIST_URL" default:"https://www.cisa.gov/sites/default/files/feeds/known_exploited_vulnerabilities.json" area:"Connettori" desc:"Elenco pubblico dei problemi usati in attacchi (catalogo KEV della CISA), o una sua copia nella rete aziendale."`
	ExploitScoresURL    string `env:"REGIA_EXPLOIT_SCORES_URL" default:"https://epss.empiricalsecurity.com/epss_scores-current.csv.gz" area:"Connettori" desc:"Elenco pubblico delle probabilità di attacco (EPSS, CSV compresso), o una sua copia nella rete aziendale."`
	ImportAllowPrivate  bool   `env:"REGIA_IMPORT_ALLOW_PRIVATE" area:"Connettori" desc:"Consente le importazioni da Jira o YouTrack su reti interne."`
}
