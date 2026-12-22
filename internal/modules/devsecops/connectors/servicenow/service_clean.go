package servicenow

import (
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/servicenow/snapi"
)

// clean normalizza e convalida l'input; gli errori escono nello stesso ordine dei controlli.
func (s *Service) clean(in *Input, prev secrets) (Config, secrets, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return Config{}, prev, invalid("name", "serve un nome (al massimo 80 caratteri)")
	}
	c := Config{Auth: strings.TrimSpace(in.Auth), Username: strings.TrimSpace(in.Username), ClientID: strings.TrimSpace(in.ClientID),
		ServiceClass: strings.TrimSpace(in.ServiceClass), ServiceFilter: strings.TrimSpace(in.ServiceFilter), CodeField: strings.TrimSpace(in.CodeField),
		DoraMode: in.DoraMode, LookbackDays: in.LookbackDays, IntervalMinutes: in.IntervalMinutes,
		PrivateNetwork: in.PrivateNetwork, UseProxy: in.UseProxy, CACertificate: strings.TrimSpace(in.CACertificate)}
	if err := s.cleanNetwork(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanServices(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanSchedule(&c); err != nil {
		return c, prev, err
	}
	if err := cleanCACertificate(&c); err != nil {
		return c, prev, err
	}
	c, sec, err := cleanAuth(in, c, prev)
	if err != nil {
		return c, prev, err
	}
	if err := cleanWebhookSecret(in, &sec); err != nil {
		return c, prev, err
	}
	return c, sec, nil
}

// cleanNetwork controlla rete interna, proxy e indirizzo base rispetto ai permessi dell'operatore.
func (s *Service) cleanNetwork(in *Input, c *Config) error {
	if c.PrivateNetwork && !s.AllowPrivate() {
		return invalid("private_network", "l'operatore non ha consentito le reti interne ai connettori (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	if c.UseProxy && s.o.Proxy == nil {
		return invalid("use_proxy", "l'operatore non ha configurato il proxy in uscita (REGIA_CONNECTOR_PROXY)")
	}
	base, err := snapi.NormalizeBaseURL(in.BaseURL, s.policy(*c))
	if err != nil {
		return invalid("base_url", err.Error())
	}
	c.BaseURL = base
	return nil
}

// cleanServices convalida classe CMDB, campo del codice, filtro, priorità e modalità DORA.
func cleanServices(in *Input, c *Config) error {
	if c.ServiceClass == "" {
		c.ServiceClass = DefaultServiceClass
	}
	if !tableRe.MatchString(c.ServiceClass) {
		return invalid("service_class", "classe CMDB non valida: è il nome della tabella, per esempio cmdb_ci_service o cmdb_ci_service_auto")
	}
	if c.CodeField != "" && !tableRe.MatchString(c.CodeField) {
		return invalid("code_field", "nome di campo non valido (per esempio u_codice_applicazione o correlation_id)")
	}
	if len(c.ServiceFilter) > 500 || strings.ContainsAny(c.ServiceFilter, "\n\r") || strings.Contains(strings.ToUpper(c.ServiceFilter), "^NQ") {
		return invalid("service_filter", "filtro non valido: una encoded query su una riga, senza ^NQ, al massimo 500 caratteri")
	}
	prio := []int{}
	for _, p := range in.Priorities {
		if p < 1 || p > 5 {
			return invalid("priorities", "le priorità vanno da 1 (critica) a 5 (pianificazione)")
		}
		if !slices.Contains(prio, p) {
			prio = append(prio, p)
		}
	}
	if len(prio) == 0 {
		prio = []int{1, 2}
	}
	slices.Sort(prio)
	c.Priorities = prio
	switch c.DoraMode {
	case "":
		c.DoraMode = DoraConfirm
	case DoraConfirm, DoraAuto:
	default:
		return invalid("dora_mode", "ammessi confirm (solo dopo conferma) e auto (contano da soli)")
	}
	return nil
}

// cleanSchedule applica i valori di serie e i limiti a finestra iniziale e intervallo.
func cleanSchedule(c *Config) error {
	if c.LookbackDays == 0 {
		c.LookbackDays = 90
	}
	if c.LookbackDays < 1 || c.LookbackDays > 730 {
		return invalid("lookback_days", "la prima lettura va da 1 a 730 giorni indietro")
	}
	if c.IntervalMinutes == 0 {
		c.IntervalMinutes = 30
	}
	if c.IntervalMinutes < 5 || c.IntervalMinutes > 1440 {
		return invalid("interval_minutes", "intervallo tra 5 minuti e 24 ore")
	}
	return nil
}

// cleanCACertificate controlla che il certificato dell'autorità interna sia leggibile.
func cleanCACertificate(c *Config) error {
	if c.CACertificate == "" {
		return nil
	}
	if len(c.CACertificate) > 20000 {
		return invalid("ca_certificate", "certificato troppo lungo")
	}
	if _, err := ghapi.NewHTTPClient(ghapi.Public, c.CACertificate, time.Second); err != nil {
		return invalid("ca_certificate", err.Error())
	}
	return nil
}

// cleanAuth convalida le credenziali e tiene i segreti già salvati se non ne arrivano di nuovi.
func cleanAuth(in *Input, c Config, prev secrets) (Config, secrets, error) {
	sec := prev
	switch c.Auth {
	case "", string(snapi.AuthBasic):
		c.Auth = string(snapi.AuthBasic)
		c.ClientID = ""
		sec.ClientSecret = ""
		if !userRe.MatchString(c.Username) {
			return c, prev, invalid("username", "serve l'utente di servizio di ServiceNow (senza spazi né due punti)")
		}
		if p := in.Password; p != "" {
			if len(p) > 500 || strings.ContainsAny(p, "\n\r") {
				return c, prev, invalid("password", "password non valida")
			}
			sec.Password = p
		}
		if sec.Password == "" {
			return c, prev, invalid("password", "serve la password dell'utente di servizio")
		}
	case string(snapi.AuthOAuth):
		c.Username = ""
		sec.Password = ""
		if c.ClientID == "" || len(c.ClientID) > 200 || strings.ContainsAny(c.ClientID, " \n\t") {
			return c, prev, invalid("client_id", "serve l'id del client OAuth registrato in ServiceNow")
		}
		if p := strings.TrimSpace(in.ClientSecret); p != "" {
			if len(p) > 500 || strings.ContainsAny(p, " \n\t") {
				return c, prev, invalid("client_secret", "segreto del client non valido")
			}
			sec.ClientSecret = p
		}
		if sec.ClientSecret == "" {
			return c, prev, invalid("client_secret", "serve il segreto del client OAuth")
		}
	default:
		return c, prev, invalid("auth", "ammessi basic (utente di servizio) e oauth (client credentials)")
	}
	return c, sec, nil
}

// cleanWebhookSecret imposta o toglie il segreto del webhook.
func cleanWebhookSecret(in *Input, sec *secrets) error {
	if w := in.WebhookSecret; w != "" {
		if len(w) < 16 || len(w) > 200 {
			return invalid("webhook_secret", "il segreto del webhook va da 16 a 200 caratteri")
		}
		sec.WebhookSecret = w
	}
	if in.RemoveWebhook {
		sec.WebhookSecret = ""
	}
	return nil
}
