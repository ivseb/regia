package shared

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"regia/internal/ai"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/engine/notify"
	"regia/internal/engine/webhooks"
	"regia/internal/modules/access"
	"regia/internal/modules/architecture"
	"regia/internal/modules/change"
	"regia/internal/modules/changemodel"
	"regia/internal/modules/collab"
	"regia/internal/modules/continuity"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	almconn "regia/internal/modules/devsecops/connectors/alm"
	gtconn "regia/internal/modules/devsecops/connectors/gitea"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	glconn "regia/internal/modules/devsecops/connectors/gitlab"
	snconn "regia/internal/modules/devsecops/connectors/servicenow"
	sonarconn "regia/internal/modules/devsecops/connectors/sonar"
	"regia/internal/modules/devsecops/contract"
	"regia/internal/modules/docplan"
	"regia/internal/modules/externals"
	"regia/internal/modules/finance"
	"regia/internal/modules/finance/asks"
	"regia/internal/modules/governance"
	"regia/internal/modules/grc"
	"regia/internal/modules/importer"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/planning"
	"regia/internal/modules/portfolio"
	"regia/internal/modules/privacy"
	"regia/internal/modules/problems"
	"regia/internal/modules/projects"
	"regia/internal/modules/report"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/sectest"
	"regia/internal/modules/sendback"
	"regia/internal/modules/testmgmt"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/webpush"
)

// SessionCookie fissa il nome condiviso per creare, leggere e cancellare il cookie della sessione web.
const SessionCookie = "regia_session"

// State raccoglie i servizi e le cache della stessa istanza. I gestori ricevono il puntatore per non copiare lo stato concorrente.
type State struct {
	BackupDir string
	Setup     *InitialSetup
	DB        *db.DB
	Auth      *auth.Service
	Engine    *engine.Service
	Approvals *approval.Service
	// «Quattro occhi» sulle modifiche sensibili (four_eyes.go).
	FourEyes     *engine.FourEyes
	Demand       *demand.Service
	Architecture *architecture.Service
	Planning     *planning.Service
	// Valutazione e priorità del portafoglio, governance.
	Portfolio         *portfolio.Service
	GovernanceService *governance.Service
	ChangeModel       *changemodel.Service
	DemandCampaigns   *demand.Campaigns // campagna di demand (demand_campaign.go)
	Events            *hub
	Log               *slog.Logger
	Web               fs.FS // contenuto compilato del frontend (può essere vuoto)
	Version           string
	Commit            string
	Source            string
	Dev               bool
	SessionTTL        time.Duration
	Collab            *collab.Service // commenti, allegati, osservatori (collaboration.go)
	Push              *webpush.Client // avvisi del browser (devices.go)
	// Accesso unico (nil = disattivato) e chiave che firma il cookie del flusso OIDC.
	OIDC     *auth.OIDC
	StateKey []byte
	// Budget e costi (finance.go).
	Finance *finance.Service
	// Asks: i soldi chiesti in più dal business o da una variazione del progetto; nil senza le approvazioni (budget_asks.go).
	Asks *asks.Service
	// Valutazioni con questionari.
	Reviews *reviews.Service
	// Work management di base e assegnazione ai team (work.go).
	Work *work.Service
	// Progetti: piano del PM, modi di consegna, Panoramica (projects.go).
	Projects *projects.Service
	// Ritorno alla richiesta e chiusura con restituzione del budget (sendback.go).
	Sendback *sendback.Service
	// pdoc: piano documentale dei progetti (modulo pianodoc, api/docplan.go).
	DocumentPlan *docplan.Service
	// Avanzamento: status report, cruscotto e portale (report.go).
	Report *report.Service
	Cache  swrCache
	// Requisiti, verifica, deroghe e gate di rilascio (requirements.go).
	Requirements *requirements.Service
	// Persone e accessi, MFA e webhook (admin.go, mfa.go, webhooks.go).
	Administration adminState
	// DevSecOps: connettore GitHub e profili di pipeline (devsecops_github.go).
	GitHub *ghconn.Service
	// DevSecOps: connettore GitLab (devsecops_gitlab.go).
	GitLab *glconn.Service
	// DevSecOps: connettore Gitea (devsecops_gitea.go).
	Gitea *gtconn.Service
	// DevSecOps: connettore ServiceNow in sola lettura (devsecops_servicenow.go).
	ServiceNow *snconn.Service
	// DevSecOps: connettore ALM/Quality Center in sola lettura (devsecops_alm.go).
	ALM *almconn.Service
	// DevSecOps: connettore SonarQube in sola lettura (devsecops_sonar.go).
	Sonar *sonarconn.Service
	// DevSecOps: API di push, pannello dell'asset, configurazione (devsecops.go).
	DevSecOps *devsecops.Service
	// Knowledge: spazi di documentazione e pagine (knowledge.go).
	Knowledge *knowledge.Service
	// Rischi, fornitori ICT e incidenti (risk.go).
	Risk *risk.Service
	// Conformità: cataloghi, controlli, applicabilità, evidenze (grc.go).
	GRC      *grc.Service
	GRCFiles *collab.FileStore
	// Import di progetti da Jira, YouTrack e CSV (imports.go).
	Importer *importer.Service
	// Moduli spenti per tenant, con cache breve (modules.go).
	Modules moduleCache
	// Dal problema all'azione (problems.go).
	Problems *problems.Service
	// I servizi che non sono nostri e che usiamo (external-services).
	Externals *externals.Service
	// Continuità operativa (continuity.go).
	Continuity *continuity.Service
	// Gestione dei test (testing.go).
	TestManagement *testmgmt.Service
	// chg: il change di esercizio come elemento con processo (change.go).
	Change *change.Service
	// Test di sicurezza pianificati (sectest.go).
	SecurityTests *sectest.Service
	// Revisione degli accessi (access.go).
	AccessService *access.Service
	// Vista DPO (privacy.go).
	Privacy *privacy.Service
	// AI: impostazioni, assistente e strumenti (ai.go).
	Assistant         *ai.Service
	OCR               DocumentReader
	LocalBriefTenants []string
	// OAuth del server MCP: limiti di frequenza degli endpoint (oauth.go).
	OauthRate *oauthLimiter
}

// Options raccoglie i servizi e i parametri forniti dal comando di avvio.
type Options struct {
	BackupDir string
	Setup     *InitialSetup
	DB        *db.DB
	Auth      *auth.Service
	Engine    *engine.Service
	Approvals *approval.Service
	Demand    *demand.Service
	Arch      *architecture.Service
	Log       *slog.Logger
	Web       fs.FS
	Version   string
	// Commit e SourceURL: il link «Codice sorgente» punta al codice in esecuzione (AGPL-3.0 §13).
	Commit     string
	SourceURL  string
	Dev        bool
	SessionTTL time.Duration
	// TrustedProxies: da questi indirizzi si accetta X-Forwarded-For per l'IP del client.
	TrustedProxies []netip.Prefix
	// FilesDir è la cartella degli allegati (<data>/files); vuota = allegati non disponibili.
	FilesDir string
	// MaxUploadBytes è il limite di un allegato (0 = 25 MB).
	MaxUploadBytes int64
	// OIDC è l'accesso unico; nil se non configurato.
	OIDC *auth.OIDC
	// StateKey firma il cookie temporaneo del flusso OIDC; vuota = chiave casuale in memoria.
	StateKey []byte
	// Reviews sono le valutazioni; nil = il server le registra sul motore.
	Reviews *reviews.Service
	// Work è il work management; nil = il server lo registra sul motore.
	Work *work.Service
	// Report è l'avanzamento; nil = il server lo registra sul motore.
	Report *report.Service
	// Requirements sono i requisiti e le deroghe; nil = il server li
	// registra sul motore.
	Requirements *requirements.Service
	// Persone e accessi, MFA e webhook (admin.go). SecretBox è la chiave applicativa
	// (segreti dei webhook); Webhooks nil = servizio creato qui, senza worker;
	// WebhookAllowPrivate toglie la protezione SSRF; InviteMail invia i link per email
	// (nil = solo link da copiare); BaseURL serve ai link assoluti.
	SecretBox           *secretbox.Box
	Webhooks            *webhooks.Service
	WebhookAllowPrivate bool
	InviteMail          notify.Sender
	BaseURL             string
	// Push consegna gli avvisi ai browser; nil = un client creato qui, senza proxy.
	Push *webpush.Client
	// DevSecOps, connettore GitHub (devsecops_github.go). GitHub nil = servizio creato qui,
	// senza job periodico; DevSecOpsIngestor salva gli oggetti del contratto (nil = non si
	// salvano, l'interfaccia lo dice); ConnectorAllowPrivate è il consenso dell'operatore
	// alle reti interne (REGIA_CONNECTOR_ALLOW_PRIVATE).
	GitHub                *ghconn.Service
	DevSecOpsIngestor     contract.Ingestor
	ConnectorAllowPrivate bool
	// DevSecOps, connettore GitLab (devsecops_gitlab.go). GitLab nil = servizio creato qui,
	// senza job periodico.
	GitLab *glconn.Service
	// DevSecOps, connettore Gitea (devsecops_gitea.go). Gitea nil = servizio creato qui,
	// senza job periodico.
	Gitea *gtconn.Service
	// DevSecOps, connettore ServiceNow in sola lettura (devsecops_servicenow.go).
	// ServiceNow nil = servizio creato qui, senza job periodico.
	ServiceNow *snconn.Service
	// DevSecOps, connettore ALM/Quality Center in sola lettura (devsecops_alm.go).
	// ALM nil = servizio creato qui, senza job periodico.
	ALM *almconn.Service
	// Le repliche solo HTTP gestiscono le richieste esplicite, senza riprendere migrazioni interrotte.
	SkipImportRecovery bool
	// DevSecOps, connettore SonarQube in sola lettura (devsecops_sonar.go).
	// Sonar nil = servizio creato qui, senza job periodico.
	Sonar *sonarconn.Service
	// Devsecops è il modulo DevSecOps; nil = il server lo registra sul
	// motore, con la verifica automatica dei requisiti.
	Devsecops *devsecops.Service
	// Knowledge è il modulo dei documenti; nil = il server lo registra sul motore.
	Knowledge *knowledge.Service
	// Risk sono rischi, fornitori ICT e incidenti; nil = il server li
	// registra sul motore.
	Risk *risk.Service
	// GRC è la conformità; nil = il server la registra sul motore.
	GRC *grc.Service
	// Import di progetti (imports.go): nil = servizio creato qui; ImportAllowPrivate permette
	// ai connettori API di raggiungere indirizzi interni (Jira o YouTrack on-premise).
	Importer           *importer.Service
	ImportAllowPrivate bool
	// AI (ai.go): nil = servizio creato qui, con il fornitore finto solo se Dev.
	AI                *ai.Service
	OCR               DocumentReader
	LocalBriefTenants []string
}

// AI è il servizio dell'AI (per il job di conservazione in serve.go).
func (s *State) AI() *ai.Service { return s.Assistant }

// Internal distingue le richieste abbandonate e le attese scadute dagli errori interni senza esporre dettagli tecnici al client.
func (s *State) Internal(w http.ResponseWriter, r *http.Request, err error) {
	// Il client ha chiuso la connessione (pagina cambiata, richiesta annullata): niente
	// da segnalare come errore interno. L'errore che arriva fin qui non è sempre
	// context.Canceled: il driver può restituire, per esempio, «failed to deallocate cached
	// statement(s): conn closed». Conta il contesto della richiesta, non il testo dell'errore.
	if requestAbandoned(r, err) {
		s.Log.Debug("richiesta annullata dal client", "error_type", fmt.Sprintf("%T", err), "request_id", RequestID(r.Context()))
		w.WriteHeader(statusClientClosedRequest)
		return
	}
	if db.AcquireTimedOut(r.Context()) {
		WriteProblem(w, r, http.StatusServiceUnavailable, "internal.unavailable", "")
		return
	}
	if errors.Is(err, auth.ErrTokenInvalid) {
		WriteProblem(w, r, http.StatusUnauthorized, "auth.invalid_token", auth.ErrTokenInvalid.Error())
		return
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "55P03", "57014":
			// Una sola istruzione può attendere più blocchi. PostgreSQL può
			// interromperla per il limite di un blocco o per quello complessivo.
			WriteProblem(w, r, http.StatusServiceUnavailable, "internal.unavailable", "")
			return
		case "22P02":
			// Anche una chiave come DEM-4 al posto di un id arriva come errore di sintassi.
			WriteProblem(w, r, http.StatusBadRequest, "request.invalid_id", "identificativo non valido")
			return
		}
	}
	s.Log.Error("errore interno", "error_type", fmt.Sprintf("%T", err), "request_id", RequestID(r.Context()))
	WriteProblem(w, r, http.StatusInternalServerError, "internal", "errore interno")
}

// statusClientClosedRequest è il codice (non standard, nato con nginx) di una richiesta
// che il client ha abbandonato prima della risposta: non è un 5xx, quindi non conta come
// errore del server nei registri e nei cruscotti.
const statusClientClosedRequest = 499

// requestAbandoned dice se la richiesta è fallita perché il client l'ha abbandonata.
func requestAbandoned(r *http.Request, err error) bool {
	return r.Context().Err() != nil || errors.Is(err, context.Canceled)
}

// SourceLink è l'indirizzo del codice in esecuzione: il commit sul repository quando è noto
// (un hash esadecimale), altrimenti il repository. Vuoto se manca il repository.
func SourceLink(repo, commit string) string {
	if repo == "" {
		return ""
	}
	if len(commit) >= 7 && len(commit) <= 40 && strings.Trim(strings.ToLower(commit), "0123456789abcdef") == "" {
		return repo + "/tree/" + commit
	}
	return repo
}

// DocumentReader limita il servizio di lettura alle operazioni HTTP richieste dai gestori dell’area.
type DocumentReader interface {
	Allowed(*auth.Principal) bool
	Forward(http.ResponseWriter, *http.Request, *auth.Principal)
}
