package contract

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/engine"
)

// Version identifica il formato dei payload JSON dell'API di push.
const Version = "regia.devsecops/v1"

// Service identifica un servizio (un repository o un componente rilasciabile) e, se noto,
// l'applicazione del catalogo a cui appartiene. Un'applicazione può avere più servizi.
type Service struct {
	Name        string `json:"name"`                  // es. orders-api; univoco nel tenant
	Repository  string `json:"repository,omitempty"`  // es. org/orders-api
	Provider    string `json:"provider,omitempty"`    // github | gitlab | gitea | azure_devops | bitbucket | other
	URL         string `json:"url,omitempty"`         // pagina del repository
	Application string `json:"application,omitempty"` // codice o chiave dell'applicazione (es. API-CLI, ARC-3); vuoto = associazione già nota
}

// CheckResult è l'esito di un controllo della pipeline.
type CheckResult struct {
	DurationMS int64          `json:"duration_ms,omitempty"`
	Name       string         `json:"name"`              // es. test, lint, secrets, dependencies, sonar, semgrep, image
	Mode       string         `json:"mode,omitempty"`    // off | warn | block
	Outcome    string         `json:"outcome"`           // passed | failed | skipped | not_run; running solo mentre la pipeline gira
	Skip       *SkipException `json:"skip,omitempty"`    // eccezione concessa (es. etichetta skip-checks)
	Summary    string         `json:"summary,omitempty"` // una riga leggibile
	URL        string         `json:"url,omitempty"`
	// Stage: la fase della pipeline a cui appartiene (Costruzione, Prove, Analisi…), nell'ordine in cui arriva.
	Stage string `json:"stage,omitempty"`
}

// SkipException è un controllo bloccante fallito ma saltato da una persona.
type SkipException struct {
	By     string `json:"by"`
	Reason string `json:"reason,omitempty"`
}

// CheckRun è l'esito complessivo dei controlli su un commit (il "verdict").
type CheckRun struct {
	DurationMS int64         `json:"duration_ms,omitempty"`
	Service    Service       `json:"service"`
	Commit     string        `json:"commit"`
	Ref        string        `json:"ref,omitempty"` // branch o PR
	RunID      string        `json:"run_id,omitempty"`
	URL        string        `json:"url,omitempty"`
	Verdict    string        `json:"verdict"` // passed | failed
	Checks     []CheckResult `json:"checks"`
	At         time.Time     `json:"at"`
	// Status: queued | running | completed (predefinito). Finché non è completed non c'è un verdetto.
	Status string `json:"status,omitempty"`
	// Target e PullRequest: il ramo di destinazione e il numero della pull request, se la pipeline gira per una.
	Target      string `json:"target,omitempty"`
	PullRequest int    `json:"pull_request,omitempty"`
}

// VulnSummary riassume le vulnerabilità di un artefatto.
type VulnSummary struct {
	Critical        int `json:"critical"`
	High            int `json:"high"`
	Medium          int `json:"medium"`
	Low             int `json:"low"`
	FixableCritical int `json:"fixable_critical"`
	FixableHigh     int `json:"fixable_high"`
}

// Release è il registro di un rilascio: in un ambiente, se Environment c'è, altrimenti una versione
// pubblicata di cui non si sa dove gira.
type Release struct {
	// Facoltativo. Elenco completo delle chiavi dichiarate nella versione, anche se vuoto.
	IncludedKeys  *[]string     `json:"included_keys,omitempty"`
	Service       Service       `json:"service"`
	Version       string        `json:"version"`
	Commit        string        `json:"commit,omitempty"`
	Image         string        `json:"image,omitempty"`
	Digest        string        `json:"digest,omitempty"`      // sha256:… dell'artefatto rilasciato
	Environment   string        `json:"environment,omitempty"` // es. prod; vuoto: solo pubblicata
	ChangeNumber  string        `json:"change_number,omitempty"`
	ChangeTitle   string        `json:"change_title,omitempty"`
	RequestedBy   string        `json:"requested_by,omitempty"`
	ApprovedBy    string        `json:"approved_by,omitempty"`
	ApprovedAt    *time.Time    `json:"approved_at,omitempty"`
	PullRequest   string        `json:"pull_request,omitempty"` // URL della PR di rilascio
	ReleaseURL    string        `json:"release_url,omitempty"`
	At            time.Time     `json:"at"`
	CVEsAtRelease *VulnSummary  `json:"cves_at_release,omitempty"`
	Checks        []CheckResult `json:"checks,omitempty"` // esiti dei controlli del commit rilasciato
	// ChangeAliases: numeri provvisori dello stesso change, sostituiti da ChangeNumber
	// (es. un numero temporaneo della pipeline prima di quello definitivo). Facoltativo.
	ChangeAliases []string `json:"change_aliases,omitempty"`
	// ChangeProvisional: il numero del change è provvisorio, quello definitivo deve ancora arrivare.
	ChangeProvisional bool `json:"change_provisional,omitempty"`
	// State: candidate | approved | published (predefinito) | withdrawn. Una versione candidata o approvata non
	// è ancora uscita.
	State string `json:"state,omitempty"`
	// PlannedFor: quando è previsto l'arrivo in produzione.
	PlannedFor *time.Time `json:"planned_for,omitempty"`
}

// Deployment è una versione in esecuzione (o tentata) in un ambiente.
type Deployment struct {
	ReworkFor   string    `json:"rework_for,omitempty"` // riferimento all’incidente che ha richiesto la consegna fuori piano
	Service     Service   `json:"service"`
	Environment string    `json:"environment"`
	Version     string    `json:"version"`
	Digest      string    `json:"digest,omitempty"`
	Status      string    `json:"status"` // running | succeeded | failed | rolled_back | waiting (approvata, non ancora installata) | removed (qui non gira più)
	At          time.Time `json:"at"`
	Source      string    `json:"source,omitempty"` // gitops | pipeline | manual
	ExternalRef string    `json:"external_ref,omitempty"`
	// URL è l'indirizzo a cui risponde l'installazione; Addresses se sono più d'uno, ognuno con chi lo raggiunge.
	URL       string    `json:"url,omitempty"`
	Addresses []Address `json:"addresses,omitempty"`
	// Exposure (internet, restricted, internal, isolated) e Platform (il nome della piattaforma, che nasce se non c'è)
	// dicono da dove si raggiunge e su che cosa gira. A ogni rilascio riuscito Regia si aggiorna; chiede a una persona
	// se contraddicono ciò che qualcuno ha scritto o se il rischio risulterebbe più basso di prima.
	Exposure string `json:"exposure,omitempty"`
	Platform string `json:"platform,omitempty"`
	// Il change e l'approvazione che hanno autorizzato l'arrivo in questo ambiente. Se mancano valgono
	// quelli del rilascio della stessa versione.
	ChangeNumber  string     `json:"change_number,omitempty"`
	ChangeTitle   string     `json:"change_title,omitempty"`
	ChangeAliases []string   `json:"change_aliases,omitempty"`
	RequestedBy   string     `json:"requested_by,omitempty"`
	ApprovedBy    string     `json:"approved_by,omitempty"`
	ApprovedAt    *time.Time `json:"approved_at,omitempty"`
	// Health: healthy | degraded | unknown, se chi installa lo sa.
	Health string `json:"health,omitempty"`
	// Temporary: l'ambiente nasce da un ramo e si spegne; resta fuori dai numeri degli altri. Branch è il ramo da
	// cui viene, ExpiresAt quando scade.
	Temporary bool       `json:"temporary,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	Branch    string     `json:"branch,omitempty"`
	// Note: che cosa si aspetta, per un'installazione in attesa (per esempio «approvazione dello store»).
	Note string `json:"note,omitempty"`
}

// Address è uno degli indirizzi a cui risponde un'installazione.
type Address struct {
	URL      string `json:"url"`
	Exposure string `json:"exposure,omitempty"`
}

// SBOM è la distinta dei componenti di un artefatto.
type SBOM struct {
	Service  Service         `json:"service"`
	Version  string          `json:"version"`
	Digest   string          `json:"digest,omitempty"`
	Format   string          `json:"format"` // cyclonedx | spdx
	Document json.RawMessage `json:"document"`
}

// Vulnerability è una vulnerabilità trovata in un artefatto.
type Vulnerability struct {
	ID       string   `json:"id"` // CVE-… o GHSA-…
	Aliases  []string `json:"aliases,omitempty"`
	Package  string   `json:"package"`
	PURL     string   `json:"purl,omitempty"`
	Version  string   `json:"version,omitempty"`
	FixedIn  string   `json:"fixed_in,omitempty"`
	Severity string   `json:"severity"`        // critical | high | medium | low | unknown
	Layer    string   `json:"layer,omitempty"` // image (base e runtime) | app (dipendenze del codice)
	URL      string   `json:"url,omitempty"`
	// Summary: il titolo o il riassunto dell'avviso, se lo scanner lo riporta (facoltativo).
	Summary string `json:"summary,omitempty"`
	// Exploited: la vulnerabilità è nel catalogo KEV (usata in attacchi nel mondo). EPSS: probabilità di
	// sfruttamento nei prossimi 30 giorni, da 0 a 1. Facoltativi: li danno alcuni scanner (grype).
	Exploited bool     `json:"exploited,omitempty"`
	EPSS      *float64 `json:"epss,omitempty"`
	// Image: l'immagine di base che porta il pacchetto (node:24-alpine), se viene da lì; ImageFile, il Dockerfile che la usa.
	Image     string `json:"image,omitempty"`
	ImageFile string `json:"image_file,omitempty"`
	// ToolState: che cosa ne ha deciso chi usa lo strumento (not_exploitable, confirmed…). Regia lo mostra e basta.
	ToolState string `json:"tool_state,omitempty"`
}

// BaseImage è l'analisi di un'immagine di partenza, fatta a parte: Report è l'output di grype o di trivy così com'è.
type BaseImage struct {
	Image           string          `json:"image"`
	File            string          `json:"file,omitempty"`
	Report          json.RawMessage `json:"report,omitempty"`
	Vulnerabilities []Vulnerability `json:"vulnerabilities,omitempty"`
}

// VulnReport è il risultato di una scansione di un artefatto.
type VulnReport struct {
	Service Service `json:"service"`
	Version string  `json:"version,omitempty"`
	Digest  string  `json:"digest,omitempty"`
	// Branch: il ramo analizzato (develop, release/1.4, la pull request), se l'analisi non è di
	// una versione in un ambiente. Dice cosa sta arrivando.
	Branch string `json:"branch,omitempty"`
	// Commit analizzato e Target, il ramo di destinazione: il confronto lo fa Regia.
	Commit string `json:"commit,omitempty"`
	Target string `json:"target,omitempty"`
	// Environment: l'ambiente in cui gira la versione analizzata (l'analisi periodica di prod).
	// Se Regia non ha ancora visto deploy del servizio in quell'ambiente, ne prende nota.
	Environment     string          `json:"environment,omitempty"`
	Scanner         string          `json:"scanner"` // grype | trivy | osv | other
	ScannedAt       time.Time       `json:"scanned_at"`
	Vulnerabilities []Vulnerability `json:"vulnerabilities"`
	// BaseImages: le immagini di partenza, analizzate a parte. I problemi che portano loro si attribuiscono a loro.
	BaseImages []BaseImage `json:"base_images,omitempty"`
	// IncludesImage: Report comprende già l'immagine costruita. Le immagini di partenza allora dicono solo da dove viene
	// un problema: ciò che la costruzione ha già aggiornato non si aggiunge.
	IncludesImage bool `json:"includes_image,omitempty"`
	// Imported: l'ha portato una persona da un foglio, non una pipeline. Non dice niente sulla salute del collegamento.
	Imported bool `json:"-"`
}

// FixAttempt è il resoconto di un tentativo di correzione delle vulnerabilità, mandato dallo
// strumento che la prepara (il correttore del CI, Renovate, una persona). Lo stesso Ref aggiorna
// lo stesso tentativo: il correttore lo manda quando apre la proposta, e di nuovo quando è
// unita, rilasciata o abbandonata.
type FixAttempt struct {
	Service     Service     `json:"service"`
	Ref         string      `json:"ref"`                    // es. hotfix/cve-12 o il numero della PR
	BaseVersion string      `json:"base_version,omitempty"` // la versione in produzione da cui parte
	Version     string      `json:"version,omitempty"`      // la versione prodotta, se già costruita
	Status      string      `json:"status"`                 // proposed | ready | merged | released | failed | abandoned
	At          time.Time   `json:"at,omitempty"`
	Engine      string      `json:"engine,omitempty"` // chi l'ha preparata
	URL         string      `json:"url,omitempty"`    // pull request o merge request
	Branch      string      `json:"branch,omitempty"`
	Summary     string      `json:"summary,omitempty"`
	Changes     []FixChange `json:"changes"`
	// Checks: gli stessi controlli misurati sulla produzione e sulla correzione.
	Checks []FixCheck `json:"checks,omitempty"`
	// Tests e Coverage: quante prove sono girate e la copertura (in percento), prima e dopo.
	Tests    *FixMeasure `json:"tests,omitempty"`
	Coverage *FixMeasure `json:"coverage,omitempty"`
	// CodeChanged: quanto codice dell'applicazione è cambiato (oltre ai file delle dipendenze).
	CodeChanged *FixCode `json:"code_changed,omitempty"`
	Fixed       []string `json:"fixed,omitempty"`     // CVE che dichiara corrette
	Remaining   []string `json:"remaining,omitempty"` // CVE che restano
	// Overrides: tutti gli override presenti nei file dopo la correzione (non solo i nuovi).
	// Assente = non lo dice; vuoto = nessuno. Chiude il debito degli override tolti.
	Overrides *[]string `json:"overrides,omitempty"`
}

// FixChange è una libreria mossa dalla correzione.
type FixChange struct {
	Package string `json:"package"`
	From    string `json:"from,omitempty"`
	To      string `json:"to,omitempty"`
	// Strategy: lockfile | direct | parent | major | override | base_image | os_packages | remove
	Strategy string `json:"strategy"`
	Parent   string `json:"parent,omitempty"` // per parent e override: la dipendenza che la include
	Layer    string `json:"layer,omitempty"`  // app | image
}

// FixCheck è un controllo misurato prima (sulla produzione) e dopo (sulla correzione).
type FixCheck struct {
	Name   string `json:"name"`   // install | build | lint | test | …
	Before string `json:"before"` // passed | failed | skipped
	After  string `json:"after"`
}

// FixMeasure è un numero prima e dopo.
type FixMeasure struct {
	Before *float64 `json:"before,omitempty"`
	After  *float64 `json:"after,omitempty"`
}

// FixCode è il codice cambiato.
type FixCode struct {
	Files int `json:"files"`
	Lines int `json:"lines"`
}

// Ingestor salva gli oggetti del contratto nel tenant della transazione. Ogni metodo è
// idempotente: lo stesso oggetto ricevuto due volte (webhook ripetuti, sincronizzazioni)
// non crea duplicati. Lo implementa il modulo devsecops; lo usano l'API di push e i connettori.
type Ingestor interface {
	IngestCheckRun(ctx context.Context, tx pgx.Tx, actor engine.Actor, c CheckRun) error
	IngestRelease(ctx context.Context, tx pgx.Tx, actor engine.Actor, r Release) error
	IngestDeployment(ctx context.Context, tx pgx.Tx, actor engine.Actor, d Deployment) error
	IngestSBOM(ctx context.Context, tx pgx.Tx, actor engine.Actor, s SBOM) error
	IngestVulnReport(ctx context.Context, tx pgx.Tx, actor engine.Actor, v VulnReport) error
}

// ReleasePruner toglie i rilasci di un servizio che il connettore non considera più tali
// (per esempio dopo la scelta dello schema dei tag: pilota home lab, difetto 5) e, se ne ha
// tolti, ricalcola le metriche DORA. keep riceve l'indirizzo della Release; i rilasci senza
// indirizzo restano. Lo implementa il modulo devsecops.
type ReleasePruner interface {
	PruneReleases(ctx context.Context, tx pgx.Tx, actor engine.Actor, svc Service, keep func(releaseURL string) bool) (int, error)
}

// ServiceIngestor registra un servizio senza altri dati: per esempio un repository scoperto
// da un connettore, o un servizio censito prima di arrivare sulla pipeline. Idempotente come
// Ingestor; lo implementa lo stesso modulo devsecops.
type ServiceIngestor interface {
	IngestService(ctx context.Context, tx pgx.Tx, actor engine.Actor, s Service) error
}
