package gitlab

import (
	"strings"
	"time"
	"unicode/utf8"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/gitlab/glapi"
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
	if err := cleanOptions(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanCACertificate(&c); err != nil {
		return c, prev, err
	}
	if c.ProfileID != "" && !validID(c.ProfileID) {
		return c, prev, invalid("profile_id", "profilo inesistente")
	}
	sec, err := cleanSecrets(in, prev)
	return c, sec, err
}

// cleanBase controlla la rete interna e l'indirizzo base rispetto ai permessi dell'operatore.
func (s *Service) cleanBase(in *Input, c *Config) error {
	if c.PrivateNetwork && !s.AllowPrivate() {
		return invalid("private_network", "l'operatore non ha consentito le reti interne ai connettori (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	base, err := glapi.NormalizeBaseURL(in.BaseURL, s.policy(*c))
	if err != nil {
		return &Error{Status: 422, Code: "validation", Field: "base_url", Msg: err.Error()}
	}
	c.BaseURL = base
	return nil
}

// cleanTargets convalida gruppi e progetti da leggere.
func cleanTargets(in *Input, c *Config) error {
	c.Groups, c.Projects = splitList(in.Groups, false), splitList(in.Projects, false)
	for _, g := range c.Groups {
		if len(g) > 400 || !pathRe.MatchString(g) {
			return invalid("groups", "percorso di gruppo non valido: "+g+" (per esempio acme o acme/piattaforma)")
		}
	}
	for _, p := range c.Projects {
		if len(p) > 400 || !pathRe.MatchString(p) || !strings.Contains(p, "/") {
			return invalid("projects", "percorso di progetto non valido: "+p+" (serve gruppo/progetto)")
		}
	}
	if len(c.Groups)+len(c.Projects) == 0 || len(c.Groups) > 20 || len(c.Projects) > 100 {
		return invalid("groups", "indica da 1 a 20 gruppi, oppure i progetti (fino a 100) per un token di progetto")
	}
	return nil
}

// cleanOptions applica i valori di serie e i limiti a intervallo, ambiente, job del verdetto e degli artefatti.
func cleanOptions(in *Input, c *Config) error {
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
		return invalid("verdict_check", "nome del job troppo lungo")
	}
	c.ArtifactJobs = splitList(in.ArtifactJobs, false)
	if len(c.ArtifactJobs) > 20 {
		return invalid("artifact_jobs", "al massimo 20 modelli di job")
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
		return prev, invalid("token", "serve il token di gruppo o di progetto (scope read_api)")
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
