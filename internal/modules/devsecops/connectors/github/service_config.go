package github

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

// Config è la configurazione salvata in integrations.config (mai segreti).
type Config struct {
	BaseURL        string   `json:"base_url"`
	Owners         []string `json:"owners"`
	AuthMode       string   `json:"auth_mode"` // app | token
	AppID          string   `json:"app_id,omitempty"`
	InstallationID string   `json:"installation_id,omitempty"`
	// AppSlug è il nome breve della App nell'URL di GitHub (App create con il manifest): serve al
	// collegamento «Installa la App».
	AppSlug            string   `json:"app_slug,omitempty"`
	IntervalMinutes    int      `json:"interval_minutes"`
	ProfileID          string   `json:"profile_id,omitempty"`
	VerdictCheck       string   `json:"verdict_check,omitempty"`
	ReleaseEnvironment string   `json:"release_environment,omitempty"`
	GitOpsRepositories []string `json:"gitops_repositories,omitempty"`
	PrivateNetwork     bool     `json:"private_network,omitempty"`
	CACertificate      string   `json:"ca_certificate,omitempty"`
	IncludeArchived    bool     `json:"include_archived,omitempty"`
	// UpdateAuthors sono gli autori, oltre a renovate[bot] e dependabot[bot], delle cui pull
	// request aperte il connettore fa aggiornamenti delle dipendenze (per esempio il bot di un
	// Renovate self-hosted).
	UpdateAuthors []string `json:"update_authors,omitempty"`
	// La GitHub App facoltativa «Regia (azioni)» (manifest.go): «Actions», «Contents», «Pull
	// requests» e «Workflows» in scrittura, installata solo sui repository scelti. Avvia le
	// operazioni e apre le pull request di adozione e di Renovate; la App di lettura resta com'è.
	// La chiave privata sta tra i segreti. Installation ID vuoto: creata ma non ancora installata.
	ActionsAppID          string `json:"actions_app_id,omitempty"`
	ActionsAppSlug        string `json:"actions_app_slug,omitempty"`
	ActionsInstallationID string `json:"actions_installation_id,omitempty"`
}

// ActionsReady dice se la App «azioni» è creata e installata.
func (c Config) ActionsReady() bool { return c.ActionsAppID != "" && c.ActionsInstallationID != "" }

// secrets sono i segreti, cifrati insieme in integrations.secret_enc.
type secrets struct {
	Token         string `json:"token,omitempty"`
	PrivateKey    string `json:"private_key,omitempty"`
	WebhookSecret string `json:"webhook_secret,omitempty"`
	// ActionsPrivateKey è la chiave della App «azioni».
	ActionsPrivateKey string `json:"actions_private_key,omitempty"`
}

func secretContext(id string) string { return "integration:" + id }

// Input crea o modifica un'integrazione. I segreti: assenti o vuoti = invariati.
type Input struct {
	Name               string   `json:"name"`
	Active             *bool    `json:"active"`
	BaseURL            string   `json:"base_url"`
	Owners             []string `json:"owners"`
	AuthMode           string   `json:"auth_mode"`
	AppID              string   `json:"app_id"`
	InstallationID     string   `json:"installation_id"`
	Token              string   `json:"token"`
	PrivateKey         string   `json:"private_key"`
	WebhookSecret      string   `json:"webhook_secret"`
	RemoveWebhook      bool     `json:"remove_webhook_secret"`
	IntervalMinutes    int      `json:"interval_minutes"`
	ProfileID          string   `json:"profile_id"`
	VerdictCheck       string   `json:"verdict_check"`
	ReleaseEnvironment string   `json:"release_environment"`
	GitOpsRepositories []string `json:"gitops_repositories"`
	PrivateNetwork     bool     `json:"private_network"`
	CACertificate      string   `json:"ca_certificate"`
	IncludeArchived    bool     `json:"include_archived"`
	UpdateAuthors      []string `json:"update_authors"`
	// pendingInstall: App appena creata con il manifest, installation ID in arrivo (manifest.go).
	pendingInstall bool
}

var (
	ownerRe = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	numRe   = regexp.MustCompile(`^[0-9]{1,20}$`)
	envRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,39}$`)
)

func (s *Service) policy(c Config) ghapi.Policy {
	switch {
	case s.o.Dev:
		return ghapi.Any
	case c.PrivateNetwork && s.o.AllowPrivate:
		return ghapi.Private
	}
	return ghapi.Public
}

// cleanOwners spezza l'elenco delle organizzazioni, ne controlla i nomi e toglie i doppi (senza badare alle maiuscole).
func cleanOwners(list []string) ([]string, error) {
	var owners []string
	for _, o := range list {
		for _, part := range strings.FieldsFunc(o, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
			if !ownerRe.MatchString(part) {
				return owners, invalid("owners", "nome di organizzazione non valido: "+part)
			}
			if !slices.ContainsFunc(owners, func(x string) bool { return strings.EqualFold(x, part) }) {
				owners = append(owners, part)
			}
		}
	}
	return owners, nil
}

// cleanGitOpsRepositories controlla i repository GitOps (organizzazione/nome) e toglie i doppi.
func cleanGitOpsRepositories(list []string) ([]string, error) {
	var repos []string
	for _, r := range list {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		o, n, ok := strings.Cut(r, "/")
		if !ok || !ownerRe.MatchString(o) || n == "" || strings.ContainsAny(n, "/ ") || len(n) > 100 {
			return repos, invalid("gitops_repositories", "repository GitOps non valido: "+r+" (serve organizzazione/nome)")
		}
		if !slices.Contains(repos, r) {
			repos = append(repos, r)
		}
	}
	return repos, nil
}

// cleanSecrets applica ai segreti salvati token, chiave privata e segreto del webhook ricevuti,
// e controlla che il metodo di autenticazione scelto abbia ciò che gli serve.
func cleanSecrets(in *Input, c *Config, prev secrets) (secrets, error) {
	sec := prev
	if t := strings.TrimSpace(in.Token); t != "" {
		if len(t) > 500 || strings.ContainsAny(t, " \n\t") {
			return prev, invalid("token", "token non valido")
		}
		sec.Token = t
	}
	if k := strings.TrimSpace(in.PrivateKey); k != "" {
		if len(k) > 20000 {
			return prev, invalid("private_key", "chiave troppo lunga")
		}
		if _, err := ghapi.ParsePrivateKey(k); err != nil {
			return prev, invalid("private_key", err.Error())
		}
		sec.PrivateKey = k + "\n"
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
	switch c.AuthMode {
	case "app":
		if !numRe.MatchString(c.AppID) {
			return prev, invalid("app_id", "serve l'App ID (un numero, nella pagina della App)")
		}
		if !numRe.MatchString(c.InstallationID) && !(in.pendingInstall && c.InstallationID == "") {
			return prev, invalid("installation_id", "serve l'installation ID (un numero, nell'URL dell'installazione)")
		}
		if sec.PrivateKey == "" {
			return prev, invalid("private_key", "serve la chiave privata della App (file .pem)")
		}
		sec.Token = "" // un segreto che non si usa non si conserva
	case "token":
		c.AppID, c.InstallationID = "", ""
		if sec.Token == "" {
			return prev, invalid("token", "serve il token")
		}
		sec.PrivateKey = ""
	default:
		return prev, invalid("auth_mode", "scegli GitHub App o token")
	}
	return sec, nil
}

// normalizeInterval imposta l'intervallo predefinito (30 minuti) e rifiuta quelli fuori misura.
func normalizeInterval(c *Config) error {
	if c.IntervalMinutes == 0 {
		c.IntervalMinutes = 30
	}
	if c.IntervalMinutes < 5 || c.IntervalMinutes > 1440 {
		return invalid("interval_minutes", "intervallo tra 5 minuti e 24 ore")
	}
	return nil
}

// checkCACertificate rifiuta un certificato troppo lungo o che il client HTTP non sa usare (vuoto = nessun certificato).
func checkCACertificate(cert string) error {
	if cert == "" {
		return nil
	}
	if len(cert) > 20000 {
		return invalid("ca_certificate", "certificato troppo lungo")
	}
	if _, err := ghapi.NewHTTPClient(ghapi.Public, cert, time.Second); err != nil {
		return invalid("ca_certificate", err.Error())
	}
	return nil
}

// clean valida l'input e prepara configurazione e segreti (prev: quelli salvati).
func (s *Service) clean(in *Input, prev secrets) (Config, secrets, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return Config{}, prev, invalid("name", "serve un nome (al massimo 80 caratteri)")
	}
	c := Config{AuthMode: in.AuthMode, AppID: strings.TrimSpace(in.AppID), InstallationID: strings.TrimSpace(in.InstallationID),
		IntervalMinutes: in.IntervalMinutes, ProfileID: strings.TrimSpace(in.ProfileID), VerdictCheck: strings.TrimSpace(in.VerdictCheck),
		ReleaseEnvironment: strings.TrimSpace(in.ReleaseEnvironment), PrivateNetwork: in.PrivateNetwork,
		CACertificate: strings.TrimSpace(in.CACertificate), IncludeArchived: in.IncludeArchived}
	if c.PrivateNetwork && !s.AllowPrivate() {
		return c, prev, invalid("private_network", "l'operatore non ha consentito le reti interne ai connettori (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	base, err := ghapi.NormalizeBaseURL(in.BaseURL, s.policy(c))
	if err != nil {
		return c, prev, &Error{Status: 422, Code: "validation", Field: "base_url", Msg: err.Error()}
	}
	c.BaseURL = base
	if c.Owners, err = cleanOwners(in.Owners); err != nil {
		return c, prev, err
	}
	if len(c.Owners) == 0 || len(c.Owners) > 20 {
		return c, prev, invalid("owners", "indica da 1 a 20 organizzazioni da leggere")
	}
	if err = normalizeInterval(&c); err != nil {
		return c, prev, err
	}
	if c.ReleaseEnvironment != "" && !envRe.MatchString(c.ReleaseEnvironment) {
		return c, prev, invalid("release_environment", "nome di ambiente non valido (minuscole, cifre, - _ .)")
	}
	if len(c.VerdictCheck) > 100 {
		return c, prev, invalid("verdict_check", "nome del controllo troppo lungo")
	}
	if c.GitOpsRepositories, err = cleanGitOpsRepositories(in.GitOpsRepositories); err != nil {
		return c, prev, err
	}
	if len(c.GitOpsRepositories) > 20 {
		return c, prev, invalid("gitops_repositories", "al massimo 20 repository GitOps")
	}
	if err = checkCACertificate(c.CACertificate); err != nil {
		return c, prev, err
	}
	if c.ProfileID != "" && !validID(c.ProfileID) {
		return c, prev, invalid("profile_id", "profilo inesistente")
	}
	if c.UpdateAuthors, err = CleanUpdateAuthors(in.UpdateAuthors); err != nil {
		return c, prev, err
	}

	sec, err := cleanSecrets(in, &c, prev)
	if err != nil {
		return c, prev, err
	}
	return c, sec, nil
}
