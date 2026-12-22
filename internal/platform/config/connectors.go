package config

// Connectors raccoglie le opzioni di rete dei connettori e degli strumenti che escono dall'istanza: proxy, accesso alla rete interna per integrazioni, webhook e importazioni, indice locale della discovery.
type Connectors struct {
	AllowPrivate        bool   `env:"REGIA_CONNECTOR_ALLOW_PRIVATE" area:"Connettori" desc:"Consente di abilitare la rete interna sulle singole integrazioni DevSecOps."`
	Proxy               string `env:"REGIA_CONNECTOR_PROXY" area:"Connettori" secret:"true" desc:"Proxy HTTP o HTTPS in uscita, eventualmente con credenziali."`
	DiscoveryIndex      bool   `env:"REGIA_DISCOVERY_INDEX" area:"Connettori" default:"true" desc:"Conserva localmente le impronte della discovery."`
	WebhookAllowPrivate bool   `env:"REGIA_WEBHOOK_ALLOW_PRIVATE" area:"Connettori" desc:"Consente ai webhook di raggiungere reti interne e indirizzi HTTP. Implicito in sviluppo."`
	ImportAllowPrivate  bool   `env:"REGIA_IMPORT_ALLOW_PRIVATE" area:"Connettori" desc:"Consente le importazioni da Jira o YouTrack su reti interne."`
}
