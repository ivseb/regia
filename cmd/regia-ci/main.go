// Comando regia-ci: lo strumento che una pipeline di CI usa per parlare con Regia (SBOM,
// vulnerabilità, controlli, rilasci, deploy, gate, test, commit, stato delle operazioni).
// Solo libreria standard: ricopia i pochi campi del contratto (docs/devsecops-api.md) invece di
// importare i moduli del server. Condivide solo la lettura delle variabili.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"regia/internal/platform/config/env"
)

// version si fissa alla compilazione con -ldflags -X.
var version = "dev"

// globali sono le impostazioni comuni a tutti i comandi: partono dalle variabili d'ambiente e i
// flag, quando ci sono, vincono.
type globali struct {
	url         string // REGIA_URL
	servizio    string // REGIA_SERVICE
	applicazion string // REGIA_APPLICATION
	versione    string // REGIA_VERSION
	ambiente    string // REGIA_ENVIRONMENT
	operazione  string // REGIA_OPERATION
	dry         bool
}

type app struct {
	where    where
	out, err io.Writer
	lookup   func(string) (string, bool)
	git      gitFn
	esegui   func(nome string, args ...string) error // lancia un programma esterno (syft, grype)
	cerca    func(nome string) (string, error)       // cerca un programma nel PATH
	http     *http.Client
	attese   []time.Duration // attese tra un tentativo e il successivo
	ora      func() time.Time
	g        globali
	token    string
	digest   string
	amb      Ambiente
}

func main() {
	a := &app{
		out: os.Stdout, err: os.Stderr, lookup: env.Lookup,
		git:    gitLocale,
		esegui: eseguiProgramma,
		cerca:  exec.LookPath,
		http:   &http.Client{Timeout: 60 * time.Second},
		attese: []time.Duration{2 * time.Second, 6 * time.Second},
		ora:    time.Now,
	}
	os.Exit(a.run(os.Args[1:]))
}

func gitLocale(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return strings.TrimRight(stdout.String(), "\r\n"), nil
}

func eseguiProgramma(nome string, args ...string) error {
	cmd := exec.Command(nome, args...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

func (a *app) env(key string) string {
	v, _ := a.lookup(key)
	return v
}

// run è il comando intero: restituisce il codice di uscita (0 bene, 1 gate bloccato, 2 errore).
func (a *app) run(args []string) int {
	settings, err := env.LoadCI(a.lookup)
	if err != nil {
		a.errore("%v", err)
		return 2
	}
	a.token, a.digest = settings.Token, settings.Digest
	a.g = globali{url: settings.URL, servizio: settings.Service, applicazion: settings.Application,
		versione: settings.Version, ambiente: settings.Environment, operazione: settings.Operation}
	a.where = where{platform: settings.Platform, exposure: settings.Exposure, fromEnv: settings.Address}
	a.amb = riconosci(a.env, a.git)

	fs := a.newFlagSet("regia-ci", true)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			a.aiuto()
			return 0
		}
		return 2
	}
	resto := fs.Args()
	if len(resto) == 0 {
		a.aiuto()
		return 2
	}
	cmd, resto := resto[0], resto[1:]
	switch cmd {
	case "help", "-h", "--help":
		a.aiuto()
		return 0
	case "version":
		fmt.Fprintf(a.out, "regia-ci %s\n", version)
		return 0
	}
	fn, ok := a.comandi()[cmd]
	if !ok {
		a.errore("comando sconosciuto: %q. Lancia «regia-ci help» per l'elenco.", cmd)
		return 2
	}
	return fn(resto)
}

// newFlagSet registra i flag comuni. conURL: --url è l'indirizzo di Regia; nel comando check
// --url è il collegamento del controllo, e per Regia resta --regia-url.
func (a *app) newFlagSet(nome string, conURL bool) *flag.FlagSet {
	fs := flag.NewFlagSet(nome, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if conURL {
		fs.StringVar(&a.g.url, "url", a.g.url, "")
	}
	fs.StringVar(&a.g.url, "regia-url", a.g.url, "")
	fs.StringVar(&a.g.servizio, "service", a.g.servizio, "")
	fs.StringVar(&a.g.applicazion, "application", a.g.applicazion, "")
	fs.StringVar(&a.g.versione, "version-id", a.g.versione, "")
	fs.StringVar(&a.g.ambiente, "environment", a.g.ambiente, "")
	fs.BoolVar(&a.g.dry, "dry-run", a.g.dry, "")
	return fs
}

// parse legge i flag di un comando; restituisce false (e stampa l'errore) se sono sbagliati.
func (a *app) parse(fs *flag.FlagSet, args []string) (ok bool, uscita int) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			a.aiuto()
			return false, 0
		}
		a.errore("flag non valido: %v", err)
		return false, 2
	}
	if fs.NArg() > 0 {
		a.errore("argomento inatteso: %q", fs.Arg(0))
		return false, 2
	}
	return true, 0
}

// errore stampa un errore su stderr, senza mai mostrare il token.
func (a *app) errore(formato string, v ...any) {
	fmt.Fprintln(a.err, "regia-ci: "+a.maschera(fmt.Sprintf(formato, v...)))
}

func (a *app) maschera(s string) string {
	if a.token != "" {
		s = strings.ReplaceAll(s, a.token, "***")
	}
	return s
}

func (a *app) aiuto() {
	fmt.Fprint(a.out, `regia-ci: lo strumento della pipeline per parlare con Regia.

Uso: regia-ci [opzioni] <comando> [opzioni del comando]

Comandi
  info        mostra cosa è stato riconosciuto (CI, repository, servizio, versione...); --json
  sbom        invia una SBOM CycloneDX o SPDX:  --file sbom.cdx.json
  vuln        invia il rapporto di grype o trivy:  --file grype.json [--scanner grype] [--environment e] [--branch b]
  scan        lancia syft e grype e invia SBOM e vulnerabilità:  (--image IMG | --dir DIR | --file F | --sbom SBOM) [--allow-empty]
              con --dockerfile Dockerfile[,altro] dice quali problemi arrivano dall'immagine di base
  analyze     cerca segreti, configurazioni sbagliate ed errori nel codice, e li invia:  [--dir .] [--only secrets,config,code] [--rules REGOLE] [--validate-secrets] [--branch b]
              gli strumenti sono nell'immagine ghcr.io/ivseb/regia-ci:analyze; --rules serve solo per gli errori nel codice
  branch      racconta il ramo o la pull request in cui gira la pipeline:  [--ref R] [--target T] [--title T] [--number N] [--state open|draft|merged|closed|deleted] [--default] [--feeds AMBIENTE] [--bot] | --file rami.json [--complete]
  check       registra l'esito di un controllo:  --name NOME --outcome passed|failed|skipped|running [--stage FASE] [--url U]
  findings    invia segreti, errori nel codice, configurazioni o licenze:  --category secret|code|config|license --file risultati.sarif|kics.json [--branch b] [--scanner S]
  checkmarx   invia i risultati di una scansione di Checkmarx One:  --file results.json [--types sca,containers,config,secrets,code] [--branch b]
              --types dice quali analisi sono state fatte: quelle senza più problemi si chiudono anche in Regia
  external    dice quali servizi di altri usa l'applicazione:  (--address HOST | --file elenco.txt | --har prova.har)... [--own DOMINI_NOSTRI] [--environment e] [--complete]
  release     registra un rilascio:  --environment prod [--change CHG] [--notes-file F]
              o una versione non ancora uscita:  --state candidate|approved|published|withdrawn [--change CHG --provisional] [--change-title T] [--change-alias VECCHIO] [--planned-for DATA]
  deploy      dichiara un deploy:  --environment prod [--status succeeded|failed|waiting|removed] [--rework-for INC-1] [--health healthy|degraded] [--note TESTO] [--temporary [--branch R] [--expires-at DATA]] [--ref TESTO] [--change CHG] [--requested-by N] [--approved-by N] [--approved-at DATA]
              dove gira e chi la raggiunge:  [--platform NOME] [--exposure internet|restricted|internal|isolated] [--address URL]...
              con più indirizzi, ognuno con chi lo raggiunge:  --address "https://sito.it internet" --address "https://console.sito.it internal"
  gate        chiede il via libera al rilascio:  --environment prod [--change X] [--require-block]  (uscita 1 se bloccato)
  junit       invia i risultati dei test:  --file junit.xml [--environment ci] [--change X]
  commits     invia i commit letti da git:  [--since RIF]
  inventory   dichiara l'elenco completo dei servizi che il repository gestisce:  --file elenco.txt [--source NOME] [--create-applications [--origin third_party|internal]]
  updates     invia l'elenco completo degli aggiornamenti delle dipendenze:  --file aggiornamenti.json [--engine renovate] [--allow-empty]
  op-status   dice a Regia a che punto è un'operazione avviata da lei:  --status running|succeeded|failed
  version     stampa la versione
  help        questo aiuto

Configurazione (la variabile d'ambiente; il flag, se c'è, vince)
  REGIA_URL          --url              indirizzo di Regia (anche --regia-url)
  REGIA_TOKEN        (solo ambiente)    token API, mai da flag
  REGIA_SERVICE      --service          servizio; predefinito il nome del repository
  REGIA_APPLICATION  --application      codice o chiave dell'applicazione (facoltativo)
  REGIA_VERSION      --version-id       versione; predefinita il tag senza la v, o git-<7 dello sha>
  REGIA_ENVIRONMENT  --environment      ambiente (prod, staging...)
  REGIA_PLATFORM     --platform         su che cosa gira, per deploy (openshift-prod)
  REGIA_EXPOSURE     --exposure         chi la raggiunge, per deploy: internet, restricted, internal o isolated
  REGIA_ADDRESS      --address          a quale indirizzo risponde, per deploy; più d'uno separati da una virgola
  REGIA_OPERATION    (solo ambiente)    numero di una richiesta avviata da Regia (OP-12)

Opzione globale
  --dry-run   stampa metodo, indirizzo e corpo (i primi 2000 caratteri) senza chiamare Regia

Impronta SHA-256 per scan, sbom, vuln, gate, release e deploy con --digest sha256:… o REGIA_DIGEST.
Per check, --duration-ms indica la durata dell'esecuzione completata in millisecondi.
Uscita: 0 bene; 1 gate bloccato; 2 errore.

Esempio
  export REGIA_URL=https://regia.azienda.it REGIA_TOKEN=myt_...
  regia-ci scan --image registry.azienda.it/clienti-api
  regia-ci gate --environment prod --change CHG0045120 && ./deploy.sh
  regia-ci deploy --environment prod
`)
}
