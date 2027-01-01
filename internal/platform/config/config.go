package config

import (
	"net/netip"
	"strings"
	"time"
)

// Config è anche la dichiarazione delle variabili. Se il tag manca, il valore
// predefinito è lo zero del tipo, la variabile è facoltativa e pubblica.
type Config struct {
	File               string `env:"REGIA_CONFIG_FILE" flag:"config" area:"Avvio" desc:"Percorso del file TOML facoltativo, selezionato solo con variabile o flag."`
	HTTPAddr           string `env:"REGIA_HTTP_ADDR" default:":8080" flag:"http" area:"Avvio" desc:"Indirizzo e porta del server HTTP."`
	DataDir            string `env:"REGIA_DATA_DIR" default:"./data" flag:"data" area:"Avvio" desc:"Cartella dei dati, delle chiavi e degli allegati."`
	SourceURL          string `env:"REGIA_SOURCE_URL" default:"https://github.com/ivseb/regia" area:"Avvio" desc:"Repository del codice sorgente mostrato nell’interfaccia."`
	Dev                bool   `env:"REGIA_DEV" flag:"dev" area:"Avvio" desc:"Solo sviluppo. Abilita log dettagliati e cookie senza Secure."`
	MemoryLimit        string `env:"GOMEMLIMIT" area:"Avvio" desc:"Solo ambiente. Limite morbido del runtime Go. Se omesso il server imposta 30 MiB."`
	DatabaseURL        string `env:"DATABASE_URL" area:"Database" secret:"true" required:"con PostgreSQL esterno" desc:"Connessione del proprietario per migrazioni e backup. Se omessa, usa PostgreSQL incluso."`
	AppDatabaseURL     string `env:"REGIA_APP_DATABASE_URL" area:"Database" secret:"true" required:"con DATABASE_URL" desc:"Connessione applicativa senza BYPASSRLS."`
	PGBinDir           string `env:"REGIA_PG_BIN" area:"Database" flag:"pg-bin" desc:"Cartella dei binari PostgreSQL. Se omessa, cerca nel pacchetto e nel PATH."`
	Database           Database
	PGTest             PGTest
	Backup             Backup
	TrustedProxies     []netip.Prefix `env:"REGIA_TRUSTED_PROXIES" area:"Sicurezza" desc:"IP o reti CIDR fidati per X-Forwarded-For, separati da spazi o virgole."`
	SessionTTL         time.Duration  `env:"REGIA_SESSION_TTL" default:"12h" area:"Sicurezza" desc:"Durata positiva delle sessioni di accesso."`
	AdminPassword      string         `env:"REGIA_ADMIN_PASSWORD" secret:"true" area:"Sicurezza" desc:"Password iniziale per tenant create o per le misure di sviluppo."`
	DevPassword        string         `env:"REGIA_DEV_PASSWORD" secret:"true" area:"Sicurezza" desc:"Password degli account di prova al primo avvio della demo su un volume nuovo."`
	MemberPassword     string         `env:"REGIA_MEMBER_PASSWORD" secret:"true" area:"Sicurezza" desc:"Password iniziale per member add."`
	Collab             Collab
	Workers            Workers
	OIDC               OIDC
	Connectors         Connectors
	LocalBriefTenants  []string `env:"REGIA_BRIEF_LOCAL_TENANTS" area:"AI" desc:"Organizzazioni abilitate al riepilogo locale, separate da virgole o spazi."`
	OCRURL             string   `env:"REGIA_OCR_URL" area:"AI" desc:"Origine HTTPS del servizio OCR senza percorso."`
	OCRTenant          string   `env:"REGIA_OCR_TENANT" area:"AI" required:"con OCR" desc:"Identificativo dell’organizzazione che può usare il servizio OCR."`
	OCRDir             string   `env:"REGIA_OCR_DIR" area:"AI" required:"con OCR" desc:"Cartella dei certificati e della chiave client per OCR."`
	MetricsAddr        string   `env:"REGIA_METRICS_ADDR" area:"Osservabilità" desc:"Indirizzo locale per le metriche Prometheus."`
	OTLPEndpoint       string   `env:"OTEL_EXPORTER_OTLP_ENDPOINT" area:"Osservabilità" desc:"Destinazione delle tracce OTLP."`
	OTLPTracesEndpoint string   `env:"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT" area:"Osservabilità" desc:"URL completo delle tracce OTLP HTTP. Prevale sull’indirizzo generale."`
	LogFormat          string   `env:"REGIA_LOG_FORMAT" default:"text" area:"Osservabilità" desc:"Formato dei log, text o json."`
	Pprof              string   `env:"REGIA_PPROF" area:"Osservabilità" desc:"Indirizzo IP di loopback e porta dei profili Go. Se omesso il servizio resta disattivato."`
}

// PGTest è separata perché anche le prove che avviano solo PostgreSQL la usano.
type PGTest struct {
	NoFsync string `env:"REGIA_PG_TEST_NOFSYNC" area:"Database" default:"0" desc:"Solo ambiente di prova. Con 1 disabilita fsync nel database incluso. Pericoloso con dati reali."`
}

// OIDC è la configurazione dell'accesso unico (authorization code con PKCE).
type OIDC struct {
	Issuer       string   `env:"REGIA_OIDC_ISSUER" area:"OIDC" desc:"URL dell’emittente. Se omesso, disattiva l’accesso unico."`
	ClientID     string   `env:"REGIA_OIDC_CLIENT_ID" area:"OIDC" required:"con OIDC" desc:"Identificativo del client."`
	ClientSecret string   `env:"REGIA_OIDC_CLIENT_SECRET" area:"OIDC" secret:"true" desc:"Segreto del client. Se omesso, il client è pubblico e usa PKCE."`
	RedirectURL  string   `env:"REGIA_OIDC_REDIRECT_URL" area:"OIDC" required:"con OIDC" desc:"URL pubblico di ritorno dopo l’accesso."`
	Name         string   `env:"REGIA_OIDC_NAME" area:"OIDC" default:"SSO" desc:"Etichetta del pulsante di accesso."`
	Scopes       []string `env:"REGIA_OIDC_SCOPES" area:"OIDC" default:"openid email profile" desc:"Ambiti richiesti separati da spazi, incluso openid."`
	Only         bool     `env:"REGIA_OIDC_ONLY" area:"OIDC" desc:"Disattiva l’accesso con password tranne per i superamministratori."`
	TrustEmail   bool     `env:"REGIA_OIDC_TRUST_EMAIL" area:"OIDC" desc:"Accetta un indirizzo email se manca email_verified. Un valore esplicitamente falso resta rifiutato."`
}

// Enabled dice se l'accesso OIDC è configurato: basta che sia indicato l'emittente (Issuer).
func (o OIDC) Enabled() bool { return o.Issuer != "" }

// Embedded dice se si usa il PostgreSQL incluso: succede quando DATABASE_URL non è impostato.
func (c Config) Embedded() bool { return c.DatabaseURL == "" }

// TraceEndpoint conserva la precedenza OTLP anche se il valore proviene dal TOML.
// Solo l'indirizzo generale richiede il suffisso del segnale.
func (c Config) TraceEndpoint() string {
	if c.OTLPTracesEndpoint != "" || c.OTLPEndpoint == "" {
		return c.OTLPTracesEndpoint
	}
	return strings.TrimRight(c.OTLPEndpoint, "/") + "/v1/traces"
}
