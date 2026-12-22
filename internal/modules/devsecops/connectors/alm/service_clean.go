package alm

import (
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

// clean normalizza e convalida l'input; gli errori escono nello stesso ordine dei controlli.
func (s *Service) clean(in *Input, prev secrets) (Config, secrets, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return Config{}, prev, invalid("name", "serve un nome (al massimo 80 caratteri)")
	}
	c := Config{Auth: strings.TrimSpace(in.Auth), Username: strings.TrimSpace(in.Username), ClientID: strings.TrimSpace(in.ClientID),
		ChangeSource: strings.TrimSpace(in.ChangeSource), ChangeField: strings.TrimSpace(in.ChangeField), ChangePattern: strings.TrimSpace(in.ChangePattern),
		AppSource: strings.TrimSpace(in.AppSource), AppField: strings.TrimSpace(in.AppField), KeepTester: in.KeepTester,
		Timezone: strings.TrimSpace(in.Timezone), LookbackDays: in.LookbackDays, IntervalMinutes: in.IntervalMinutes,
		PrivateNetwork: in.PrivateNetwork, UseProxy: in.UseProxy, CACertificate: strings.TrimSpace(in.CACertificate)}
	if err := s.cleanNetwork(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanProjects(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanChange(&c); err != nil {
		return c, prev, err
	}
	if err := cleanAppSource(&c); err != nil {
		return c, prev, err
	}
	if err := cleanDefectClosed(in, &c); err != nil {
		return c, prev, err
	}
	if err := cleanSchedule(&c); err != nil {
		return c, prev, err
	}
	if err := cleanCACertificate(&c); err != nil {
		return c, prev, err
	}
	return cleanAuth(in, c, prev)
}

// cleanNetwork controlla rete interna, proxy e indirizzo base rispetto ai permessi dell'operatore.
func (s *Service) cleanNetwork(in *Input, c *Config) error {
	if c.PrivateNetwork && !s.AllowPrivate() {
		return invalid("private_network", "l'operatore non ha consentito le reti interne ai connettori (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	if c.UseProxy && s.o.Proxy == nil {
		return invalid("use_proxy", "l'operatore non ha configurato il proxy in uscita (REGIA_CONNECTOR_PROXY)")
	}
	base, err := almapi.NormalizeBaseURL(in.BaseURL, s.policy(*c))
	if err != nil {
		return invalid("base_url", err.Error())
	}
	c.BaseURL = base
	return nil
}

// cleanProjects elimina i progetti vuoti e doppi e ne limita il numero.
func cleanProjects(in *Input, c *Config) error {
	c.Projects = []Project{}
	seen := map[string]bool{}
	for _, p := range in.Projects {
		p.Domain, p.Project = strings.TrimSpace(p.Domain), strings.TrimSpace(p.Project)
		if p.Domain == "" && p.Project == "" {
			continue
		}
		if !nameRe.MatchString(p.Domain) || !nameRe.MatchString(p.Project) {
			return invalid("projects", "dominio e progetto vanno scritti come in ALM (lettere, cifre, _ - . e spazi)")
		}
		if k := strings.ToLower(p.key()); !seen[k] {
			seen[k] = true
			c.Projects = append(c.Projects, p)
		}
	}
	if len(c.Projects) == 0 {
		return invalid("projects", "indica almeno un progetto ALM (dominio e progetto)")
	}
	if len(c.Projects) > 50 {
		return invalid("projects", "al massimo 50 progetti per integrazione")
	}
	return nil
}

// cleanChange convalida dove sta il numero di change, il suo campo e l'espressione che lo estrae.
func cleanChange(c *Config) error {
	switch c.ChangeSource {
	case "":
		c.ChangeSource = ChangeTestSetField
	case ChangeTestSetField, ChangeTestSetName, ChangeCycleField, ChangeReleaseField:
	default:
		return invalid("change_source", "il numero di change sta in un campo del test set, nel nome del test set, in un campo del ciclo o della release")
	}
	if c.ChangeSource == ChangeTestSetName {
		c.ChangeField = ""
	} else {
		if c.ChangeField == "" && c.ChangeSource == ChangeTestSetField {
			c.ChangeField = DefaultChangeField
		}
		if !fieldRe.MatchString(c.ChangeField) {
			return invalid("change_field", "serve il nome del campo di ALM, per esempio user-01 (si vede in Customization → Project Entities)")
		}
	}
	if c.ChangePattern == "" {
		c.ChangePattern = DefaultChangePattern
	}
	if len(c.ChangePattern) > 200 {
		return invalid("change_pattern", "espressione troppo lunga")
	}
	if _, err := regexp.Compile(c.ChangePattern); err != nil {
		return invalid("change_pattern", "espressione regolare non valida: "+err.Error())
	}
	return nil
}

// cleanAppSource convalida da dove si riconosce l'applicazione.
func cleanAppSource(c *Config) error {
	switch c.AppSource {
	case "":
		c.AppSource = AppProject
	case AppProject, AppFolder, AppTestSetField:
	default:
		return invalid("app_source", "l'applicazione si riconosce dal progetto, dalla cartella del Test Lab o da un campo del test set")
	}
	if c.AppSource == AppTestSetField {
		if !fieldRe.MatchString(c.AppField) {
			return invalid("app_field", "serve il nome del campo del test set con l'applicazione, per esempio user-02")
		}
	} else {
		c.AppField = ""
	}
	return nil
}

// cleanDefectClosed ripulisce l'elenco degli stati chiusi dei difetti, con i valori di serie se manca.
func cleanDefectClosed(in *Input, c *Config) error {
	c.DefectClosed = []string{}
	for _, st := range in.DefectClosed {
		if st = strings.TrimSpace(st); st != "" && utf8.RuneCountInString(st) <= 60 && !slices.ContainsFunc(c.DefectClosed, func(x string) bool { return strings.EqualFold(x, st) }) {
			c.DefectClosed = append(c.DefectClosed, st)
		}
	}
	if in.DefectClosed == nil {
		c.DefectClosed = []string{"Closed", "Rejected"}
	}
	if len(c.DefectClosed) > 20 {
		return invalid("defect_closed", "al massimo 20 stati chiusi")
	}
	return nil
}

// cleanSchedule applica i valori di serie e i limiti a fuso orario, finestra iniziale e intervallo.
func cleanSchedule(c *Config) error {
	if c.Timezone == "" {
		c.Timezone = "Europe/Rome"
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return invalid("timezone", "fuso orario sconosciuto: "+c.Timezone)
	}
	if c.LookbackDays == 0 {
		c.LookbackDays = 90
	}
	if c.LookbackDays < 1 || c.LookbackDays > 1095 {
		return invalid("lookback_days", "la prima lettura va da 1 a 1095 giorni indietro")
	}
	if c.IntervalMinutes == 0 {
		c.IntervalMinutes = 60
	}
	if c.IntervalMinutes < 10 || c.IntervalMinutes > 1440 {
		return invalid("interval_minutes", "intervallo tra 10 minuti e 24 ore (ogni lettura occupa una licenza di ALM per qualche secondo)")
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
	case "", string(almapi.AuthAPIKey):
		c.Auth = string(almapi.AuthAPIKey)
		c.Username = ""
		sec.Password = ""
		if c.ClientID == "" || len(c.ClientID) > 200 || strings.ContainsAny(c.ClientID, " \n\t<>&") {
			return c, prev, invalid("client_id", "serve il client id dell'API key (Site Administration → API Key Management)")
		}
		if p := strings.TrimSpace(in.ClientSecret); p != "" {
			if len(p) > 500 || strings.ContainsAny(p, "\n\r") {
				return c, prev, invalid("client_secret", "segreto non valido")
			}
			sec.ClientSecret = p
		}
		if sec.ClientSecret == "" {
			return c, prev, invalid("client_secret", "serve il segreto dell'API key")
		}
	case string(almapi.AuthUser):
		c.ClientID = ""
		sec.ClientSecret = ""
		if !userRe.MatchString(c.Username) {
			return c, prev, invalid("username", "serve l'utente di servizio di ALM (senza spazi)")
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
	default:
		return c, prev, invalid("auth", "ammessi apikey (API key) e user (utente di servizio)")
	}
	return c, sec, nil
}
