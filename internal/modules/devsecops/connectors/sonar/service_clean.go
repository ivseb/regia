package sonar

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/sonar/sonarapi"
	"regia/internal/platform/clip"
)

// clean normalizza e convalida l'input; gli errori escono nello stesso ordine dei controlli.
func (s *Service) clean(in *Input, prev secrets) (Config, secrets, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return Config{}, prev, invalid("name", "serve un nome (al massimo 80 caratteri)")
	}
	c := Config{Organization: strings.TrimSpace(in.Organization), Branch: strings.TrimSpace(in.Branch), IntervalMinutes: in.IntervalMinutes,
		PrivateNetwork: in.PrivateNetwork, UseProxy: in.UseProxy, CACertificate: strings.TrimSpace(in.CACertificate)}
	if err := s.cleanBase(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanOrganization(&c); err != nil {
		return c, prev, err
	}
	if err := cleanProjectKeys(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanSchedule(&c); err != nil {
		return c, prev, err
	}
	if err := cleanCACertificate(&c); err != nil {
		return c, prev, err
	}
	sec, err := cleanToken(in, prev)
	return c, sec, err
}

// cleanBase controlla rete interna, proxy e indirizzo base rispetto ai permessi dell'operatore.
func (s *Service) cleanBase(in *Input, c *Config) error {
	if c.PrivateNetwork && !s.AllowPrivate() {
		return invalid("private_network", "l'operatore non ha consentito le reti interne ai connettori (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	if c.UseProxy && s.o.Proxy == nil {
		return invalid("use_proxy", "l'operatore non ha configurato il proxy in uscita (REGIA_CONNECTOR_PROXY)")
	}
	base, err := sonarapi.NormalizeBaseURL(in.BaseURL, s.policy(*c))
	if err != nil {
		return invalid("base_url", err.Error())
	}
	c.BaseURL = base
	c.Cloud = sonarapi.IsCloud(base)
	return nil
}

// cleanOrganization richiede l'organizzazione su SonarQube Cloud e ne controlla la forma altrove.
func cleanOrganization(c *Config) error {
	if c.Cloud {
		if !orgRe.MatchString(c.Organization) {
			return invalid("organization", "su SonarQube Cloud serve la chiave dell'organizzazione (si vede in My Account → Organizations)")
		}
	} else if c.Organization != "" && !orgRe.MatchString(c.Organization) {
		return invalid("organization", "chiave dell'organizzazione non valida")
	}
	return nil
}

// cleanProjectKeys toglie chiavi vuote e doppie, ne controlla la forma e limita ramo e numero.
func cleanProjectKeys(in *Input, c *Config) error {
	c.ProjectKeys = []string{}
	seen := map[string]bool{}
	for _, k := range in.ProjectKeys {
		if k = strings.TrimSpace(k); k == "" || seen[k] {
			continue
		}
		if !keyRe.MatchString(k) {
			return invalid("project_keys", fmt.Sprintf("chiave di progetto non valida: «%s» (lettere, cifre e - _ . :)", clip.Runes(k, 60)))
		}
		seen[k] = true
		c.ProjectKeys = append(c.ProjectKeys, k)
	}
	if len(c.ProjectKeys) > 500 {
		return invalid("project_keys", "al massimo 500 progetti indicati per chiave: per di più lascia vuoto e Regia legge tutti quelli visibili al token")
	}
	if c.Branch != "" && !branchRe.MatchString(c.Branch) {
		return invalid("branch", "nome del ramo non valido")
	}
	return nil
}

// cleanSchedule applica il valore di serie e i limiti all'intervallo.
func cleanSchedule(c *Config) error {
	if c.IntervalMinutes == 0 {
		c.IntervalMinutes = 60
	}
	if c.IntervalMinutes < 10 || c.IntervalMinutes > 1440 {
		return invalid("interval_minutes", "intervallo tra 10 minuti e 24 ore")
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

// cleanToken tiene il token già salvato se non ne arriva uno nuovo.
func cleanToken(in *Input, prev secrets) (secrets, error) {
	sec := prev
	if t := strings.TrimSpace(in.Token); t != "" {
		if len(t) > 500 || strings.ContainsAny(t, " \n\r\t") {
			return prev, invalid("token", "token non valido")
		}
		sec.Token = t
	}
	if sec.Token == "" {
		return prev, invalid("token", "serve il token di un utente con il permesso «Browse» sui progetti (My Account → Security)")
	}
	return sec, nil
}
