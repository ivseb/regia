package env

import "errors"

// CI raccoglie solo le impostazioni del client, indipendenti da quelle del server.
type CI struct {
	URL         string `env:"REGIA_URL" area:"CI" required:"per le API" desc:"Indirizzo pubblico di Regia per le pipeline."`
	Token       string `env:"REGIA_TOKEN" area:"CI" secret:"true" required:"per le API" desc:"Token API usato da regia-ci."`
	Service     string `env:"REGIA_SERVICE" area:"CI" desc:"Servizio. Se omesso, usa il nome del repository."`
	Application string `env:"REGIA_APPLICATION" area:"CI" desc:"Codice o chiave dell’applicazione."`
	Version     string `env:"REGIA_VERSION" area:"CI" desc:"Versione. Se omessa, usa il tag o il commit."`
	Environment string `env:"REGIA_ENVIRONMENT" area:"CI" desc:"Ambiente destinatario del deploy o del gate."`
	Operation   string `env:"REGIA_OPERATION" area:"CI" desc:"Identificativo della richiesta di operazione da aggiornare."`
	Platform    string `env:"REGIA_PLATFORM" area:"CI" desc:"Piattaforma su cui gira ciò che si installa, per esempio openshift-prod."`
	Exposure    string `env:"REGIA_EXPOSURE" area:"CI" desc:"Chi raggiunge ciò che si installa: internet, restricted, internal o isolated."`
	Address     string `env:"REGIA_ADDRESS" area:"CI" desc:"Indirizzo a cui risponde ciò che si installa; più d’uno separati da una virgola."`
	Digest      string `env:"REGIA_DIGEST" area:"CI" desc:"Impronta SHA-256 del pacchetto da dichiarare."`
}

// LoadCI non richiede la configurazione del server sulla macchina che esegue la pipeline.
func LoadCI(lookup func(string) (string, bool)) (CI, error) {
	var c CI
	var errs []error
	for _, f := range Fields(&c) {
		v, _, err := f.Read(lookup)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		f.Value.SetString(v)
	}
	return c, errors.Join(errs...)
}
