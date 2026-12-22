package gitea

import (
	"strings"
	"time"
	"unicode/utf8"

	"regia/internal/modules/devsecops/connectors/gitea/giteaapi"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

// clean normalizza e convalida l'input; gli errori escono nello stesso ordine dei controlli.
func (s *Service) clean(in *Input, prev secrets) (Config, secrets, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return Config{}, prev, invalid("name", "serve un nome (al massimo 80 caratteri)")
	}
	c := Config{IntervalMinutes: in.IntervalMinutes, ProfileID: strings.TrimSpace(in.ProfileID), VerdictCheck: strings.TrimSpace(in.VerdictCheck),
		ReleaseEnvironment: strings.TrimSpace(in.ReleaseEnvironment), PrivateNetwork: in.PrivateNetwork,
		CACertificate: strings.TrimSpace(in.CACertificate), IncludeArchived: in.IncludeArchived}
	if err := s.cleanBase(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanTargets(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanOptions(&c); err != nil {
		return c, prev, err
	}
	if err := cleanCACertificate(&c); err != nil {
		return c, prev, err
	}
	if c.ProfileID != "" && !validID(c.ProfileID) {
		return c, prev, invalid("profile_id", "profilo inesistente")
	}
	var err error
	if c.UpdateAuthors, err = ghconn.CleanUpdateAuthors(in.UpdateAuthors); err != nil {
		return c, prev, err
	}
	sec, err := cleanSecrets(in, prev)
	return c, sec, err
}

// cleanBase controlla la rete interna e l'indirizzo base rispetto ai permessi dell'operatore.
func (s *Service) cleanBase(in *Input, c *Config) error {
	if c.PrivateNetwork && !s.AllowPrivate() {
		return invalid("private_network", "l'operatore non ha consentito le reti interne ai connettori (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	base, err := giteaapi.NormalizeBaseURL(in.BaseURL, s.policy(*c))
	if err != nil {
		return &Error{Status: 422, Code: "validation", Field: "base_url", Msg: err.Error()}
	}
	c.BaseURL = base
	return nil
}

// cleanTargets convalida proprietari e repository da leggere.
func cleanTargets(in *Input, c *Config) error {
	c.Owners, c.Repositories = splitList(in.Owners, false), splitList(in.Repositories, false)
	for _, o := range c.Owners {
		if len(o) > 100 || !ownerRe.MatchString(o) {
			return invalid("owners", "nome di proprietario non valido: "+o+" (un'organizzazione o un utente, per esempio acme)")
		}
	}
	for _, r := range c.Repositories {
		if len(r) > 250 || !repoRe.MatchString(r) {
			return invalid("repositories", "repository non valido: "+r+" (serve proprietario/repository)")
		}
	}
	if len(c.Owners)+len(c.Repositories) == 0 || len(c.Owners) > 20 || len(c.Repositories) > 100 {
		return invalid("owners", "indica da 1 a 20 proprietari (organizzazioni o utenti), oppure i repository (fino a 100)")
	}
	return nil
}

// cleanOptions applica i valori di serie e i limiti a intervallo, ambiente e controllo del verdetto.
func cleanOptions(c *Config) error {
	if c.IntervalMinutes == 0 {
		c.IntervalMinutes = 30
	}
	if c.IntervalMinutes < 5 || c.IntervalMinutes > 1440 {
		return invalid("interval_minutes", "intervallo tra 5 minuti e 24 ore")
	}
	if c.ReleaseEnvironment != "" && !envRe.MatchString(c.ReleaseEnvironment) {
		return invalid("release_environment", "nome di ambiente non valido (minuscole, cifre, - _ .)")
	}
	if len(c.VerdictCheck) > 100 {
		return invalid("verdict_check", "nome del controllo troppo lungo")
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

// cleanSecrets tiene i segreti già salvati se non ne arrivano di nuovi e gestisce quello del webhook.
func cleanSecrets(in *Input, prev secrets) (secrets, error) {
	sec := prev
	if t := strings.TrimSpace(in.Token); t != "" {
		if len(t) > 500 || strings.ContainsAny(t, " \n\t") {
			return prev, invalid("token", "token non valido")
		}
		sec.Token = t
	}
	if sec.Token == "" {
		return prev, invalid("token", "serve il token di accesso di Gitea (permessi di sola lettura)")
	}
	if w := in.WebhookSecret; w != "" {
		if len(w) < 16 || len(w) > 200 {
			return prev, invalid("webhook_secret", "il segreto del webhook va da 16 a 200 caratteri")
		}
		sec.WebhookSecret = w
	}
	if in.RemoveWebhook {
		sec.WebhookSecret = ""
	}
	return sec, nil
}
