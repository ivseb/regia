// Package servicenow è il connettore ServiceNow di DevSecOps, in sola lettura. ServiceNow
// resta il sistema degli incidenti, delle change e della CMDB: Regia non lo sostituisce e
// non vi scrive mai (niente incidenti creati, niente note). Quando serve, è ServiceNow a
// chiamare Regia, per esempio un flow che interroga il gate di rilascio prima del CAB.
//
//   - Integrazione (tabella integrations, kind servicenow): indirizzo dell'istanza,
//     autenticazione (utente di servizio in Basic oppure OAuth client credentials), classe
//     CMDB dei servizi, priorità degli incidenti, regola delle metriche DORA, intervallo,
//     rete interna, proxy, CA interna. I segreti sono cifrati con la chiave applicativa e
//     non tornano mai (service.go).
//   - Scoperta dei servizi della classe CMDB scelta e proposta di associazione alle
//     applicazioni del catalogo, confermata da una persona; solo i servizi associati si
//     sincronizzano (services.go).
//   - Sincronizzazione incrementale con cursore su sys_updated_on: incidenti delle priorità
//     scelte e change request dei servizi associati, più le change già note a Regia per
//     numero (sync.go). Si conservano solo i campi minimi, con il link.
//   - Incidenti e change visti da Regia: elenco, proposta di incidente di Regia, decisione
//     sulle metriche DORA (records.go).
//   - Webhook facoltativo, firmato con HMAC-SHA256 e deduplicato (webhook.go).
//
// Condivide con gli altri connettori le tabelle generiche (connector_*), la politica SSRF e
// la CA interna (ghapi) e il proxy in uscita (outbound).
package servicenow

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/outbound"
	"regia/internal/modules/devsecops/connectors/servicenow/internal/servicenowsql"
	"regia/internal/modules/devsecops/connectors/servicenow/snapi"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
	"regia/internal/platform/telemetry"
)

// Kind è il tipo dell'integrazione nella tabella integrations.
const Kind = "servicenow"

// Error è un errore da mostrare così com'è (stessa forma degli altri connettori).
type Error = ghconn.Error

// Actor è chi configura o avvia (amministratore del tenant).
type Actor = ghconn.Actor

func invalid(field, msg string) error {
	return &Error{Status: 422, Code: "validation", Field: field, Msg: msg}
}

var (
	// ErrNotFound: l'integrazione ServiceNow non esiste nell'organizzazione (404).
	ErrNotFound = &Error{Status: 404, Code: "integration.not_found", Msg: "integrazione inesistente"}
	// ErrServiceNotFound: il servizio CMDB non esiste per questa integrazione (404).
	ErrServiceNotFound = &Error{Status: 404, Code: "servicenow.service_not_found", Msg: "servizio CMDB inesistente"}
	// ErrRecordNotFound: l'incidente o il change di ServiceNow non esiste (404).
	ErrRecordNotFound = &Error{Status: 404, Code: "servicenow.record_not_found", Msg: "incidente o change di ServiceNow inesistente"}
	// ErrBusy: per questa integrazione c'è già una sincronizzazione in corso (409): non se ne avvia una seconda.
	ErrBusy = &Error{Status: 409, Code: "sync.running", Msg: "una sincronizzazione di questa integrazione è già in corso"}
)

// Options configura il servizio.
type Options struct {
	DB  *db.DB
	Box *secretbox.Box
	// Dora, se implementa contract.DoraRecomputer (il modulo devsecops), ricalcola le
	// metriche dopo la prima sincronizzazione riuscita.
	Dora any
	// Dev toglie la protezione SSRF (http e indirizzi locali: il finto ServiceNow).
	Dev bool
	// AllowPrivate è il consenso dell'operatore alle reti interne (REGIA_CONNECTOR_ALLOW_PRIVATE).
	AllowPrivate bool
	// Proxy è il proxy in uscita dell'operatore (REGIA_CONNECTOR_PROXY); nil = nessuno.
	Proxy *url.URL
	// Resolver risolve i nomi per il controllo della destinazione dietro il proxy (test).
	Resolver outbound.Resolver
	Log      *slog.Logger
	// Timeout di una risposta di ServiceNow (default 30 s).
	Timeout time.Duration
	// MaxWait è l'attesa massima per un limite di velocità (default 60 s).
	MaxWait time.Duration
	Sleep   func(context.Context, time.Duration) error
	Now     func() time.Time
}

// Service gestisce le integrazioni ServiceNow di tutti i tenant.
type Service struct {
	o       Options
	mu      sync.Mutex
	clients map[string]*http.Client
	wg      sync.WaitGroup
}

// New crea il servizio. Senza indicazioni usa una chiave dei segreti casuale (valida solo per il processo), il log predefinito e 30 s di attesa per risposta.
func New(o Options) *Service {
	if o.Box == nil {
		o.Box = secretbox.Random()
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return &Service{o: o, clients: map[string]*http.Client{}}
}

// AllowPrivate dice se l'operatore consente le reti interne.
func (s *Service) AllowPrivate() bool { return s.o.AllowPrivate || s.o.Dev }

// Dev dice se la protezione SSRF è spenta (modalità sviluppo).
func (s *Service) Dev() bool { return s.o.Dev }

// Proxy è il proxy dell'operatore senza credenziali ("" = nessuno).
func (s *Service) Proxy() string { return outbound.Redacted(s.o.Proxy) }

// WaitIdle aspetta la fine delle sincronizzazioni avviate in background (test, arresto).
func (s *Service) WaitIdle() { s.wg.Wait() }

// ---------------------------------------------------------------------
// Configurazione
// ---------------------------------------------------------------------

// Regole delle metriche DORA per gli incidenti di ServiceNow.
const (
	DoraConfirm = "confirm" // contano solo dopo la conferma di una persona (predefinita)
	DoraAuto    = "auto"    // contano da soli
)

// DefaultServiceClass è la classe CMDB predefinita dei servizi: cmdb_ci_service comprende
// anche le sue sottoclassi (application service, servizi tecnici) ed è la tabella del campo
// «Servizio» (business_service) di incidenti e change.
const DefaultServiceClass = "cmdb_ci_service"

// Config è la configurazione salvata in integrations.config (mai segreti).
type Config struct {
	BaseURL         string `json:"base_url"`
	Auth            string `json:"auth"` // basic | oauth
	Username        string `json:"username,omitempty"`
	ClientID        string `json:"client_id,omitempty"`
	ServiceClass    string `json:"service_class"`
	ServiceFilter   string `json:"service_filter,omitempty"` // encoded query aggiuntiva sulla classe
	CodeField       string `json:"code_field,omitempty"`     // campo del CI con il codice dell'applicazione
	Priorities      []int  `json:"priorities"`
	DoraMode        string `json:"dora_mode"`
	LookbackDays    int    `json:"lookback_days"`
	IntervalMinutes int    `json:"interval_minutes"`
	PrivateNetwork  bool   `json:"private_network,omitempty"`
	UseProxy        bool   `json:"use_proxy,omitempty"`
	CACertificate   string `json:"ca_certificate,omitempty"`
}

type secrets struct {
	Password      string `json:"password,omitempty"`
	ClientSecret  string `json:"client_secret,omitempty"`
	WebhookSecret string `json:"webhook_secret,omitempty"`
}

func secretContext(id string) string { return "integration:" + id }

// Input crea o modifica un'integrazione. I segreti: assenti o vuoti = invariati.
type Input struct {
	Name            string `json:"name"`
	Active          *bool  `json:"active"`
	BaseURL         string `json:"base_url"`
	Auth            string `json:"auth"`
	Username        string `json:"username"`
	Password        string `json:"password"`
	ClientID        string `json:"client_id"`
	ClientSecret    string `json:"client_secret"`
	ServiceClass    string `json:"service_class"`
	ServiceFilter   string `json:"service_filter"`
	CodeField       string `json:"code_field"`
	Priorities      []int  `json:"priorities"`
	DoraMode        string `json:"dora_mode"`
	LookbackDays    int    `json:"lookback_days"`
	IntervalMinutes int    `json:"interval_minutes"`
	PrivateNetwork  bool   `json:"private_network"`
	UseProxy        bool   `json:"use_proxy"`
	CACertificate   string `json:"ca_certificate"`
	WebhookSecret   string `json:"webhook_secret"`
	RemoveWebhook   bool   `json:"remove_webhook_secret"`
}

var (
	tableRe = regexp.MustCompile(`^[a-z][a-z0-9_]{1,79}$`)
	userRe  = regexp.MustCompile(`^[^\s:]{1,100}$`)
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

// Integration è un'integrazione come appare nella configurazione (mai i segreti).
type Integration struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Active           bool              `json:"active"`
	Config           Config            `json:"config"`
	HasPassword      bool              `json:"has_password"`
	HasClientSecret  bool              `json:"has_client_secret"`
	HasWebhookSecret bool              `json:"has_webhook_secret"`
	WebhookPath      string            `json:"webhook_path"`
	Services         ghconn.RepoCounts `json:"services"`
	Records          RecordCounts      `json:"records"`
	Sync             SyncState         `json:"sync"`
	CreatedAt        time.Time         `json:"created_at"`
	UpdatedAt        time.Time         `json:"updated_at"`
}

// RecordCounts sono i numeri degli incidenti e delle change letti.
type RecordCounts struct {
	Incidents int `json:"incidents"`
	// Pending: gli incidenti in attesa di una decisione che «Rischi e incidenti» propone davvero (records.go,
	// proposable): zero se l'integrazione è disattivata, perché allora non propone nulla.
	Pending int `json:"pending"`
	// Held: quelli che attenderebbero una decisione ma non vengono proposti perché l'integrazione è disattivata.
	Held    int `json:"held"`
	Changes int `json:"changes"`
}

// SyncState è lo stato della sincronizzazione di un'integrazione.
type SyncState struct {
	NextRunAt      *time.Time `json:"next_run_at"`
	Running        bool       `json:"running"`
	LastStartedAt  *time.Time `json:"last_started_at"`
	LastFinishedAt *time.Time `json:"last_finished_at"`
	LastStatus     *string    `json:"last_status"`
	LastError      *string    `json:"last_error"`
}

func audited(ctx context.Context, tx pgx.Tx, a Actor, action, entityType, id string, payload any) error {
	return audit.AppendPayload(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP}, payload)
}

// List elenca le integrazioni ServiceNow del tenant.
func (s *Service) List(ctx context.Context, tenantID string) ([]Integration, error) {
	out := []Integration{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := servicenowsql.New(tx).Integrations(ctx, nil)
		if err != nil {
			return err
		}
		for _, r := range rows {
			it, _, err := s.integrationFromRow(r)
			if err != nil {
				return err
			}
			out = append(out, *it)
		}
		return nil
	})
	return out, err
}

// Get restituisce un'integrazione.
func (s *Service) Get(ctx context.Context, tenantID, id string) (*Integration, error) {
	var it *Integration
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, _, err = s.load(ctx, tx, id)
		return err
	})
	return it, err
}

func (s *Service) load(ctx context.Context, tx pgx.Tx, id string) (*Integration, secrets, error) {
	if !validID(id) {
		return nil, secrets{}, ErrNotFound
	}
	rows, err := servicenowsql.New(tx).Integrations(ctx, &id)
	if err != nil {
		return nil, secrets{}, err
	}
	if len(rows) == 0 {
		return nil, secrets{}, ErrNotFound
	}
	return s.integrationFromRow(rows[0])
}

func (s *Service) seal(id string, sec secrets) ([]byte, error) {
	b, _ := json.Marshal(sec)
	return s.o.Box.Seal(b, secretContext(id))
}

// Create crea un'integrazione ServiceNow.
func (s *Service) Create(ctx context.Context, a Actor, in Input) (string, error) {
	c, sec, err := s.clean(&in, secrets{})
	if err != nil {
		return "", err
	}
	id := db.NewID()
	sealed, err := s.seal(id, sec)
	if err != nil {
		return "", err
	}
	active := in.Active == nil || *in.Active
	cfg, _ := json.Marshal(c)
	err = s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		q := servicenowsql.New(tx)
		n, err := q.CountIntegrations(ctx)
		if err != nil {
			return err
		}
		if n >= 5 {
			return invalid("name", "al massimo 5 integrazioni ServiceNow per organizzazione")
		}
		if err := q.InsertIntegration(ctx, servicenowsql.InsertIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		if err := q.InsertSyncState(ctx, id); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.servicenow.create", "integration", id, auditConfig(c, sec))
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// Update modifica un'integrazione; i segreti non indicati restano.
func (s *Service) Update(ctx context.Context, a Actor, id string, in Input) error {
	return s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		cur, prev, err := s.load(ctx, tx, id)
		if err != nil {
			return err
		}
		c, sec, err := s.clean(&in, prev)
		if err != nil {
			return err
		}
		sealed, err := s.seal(id, sec)
		if err != nil {
			return err
		}
		active := cur.Active
		if in.Active != nil {
			active = *in.Active
		}
		cfg, _ := json.Marshal(c)
		q := servicenowsql.New(tx)
		if err := q.UpdateIntegration(ctx, servicenowsql.UpdateIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		// L'intervallo è validato da clean entro i limiti consentiti.
		if err := q.BringSyncForward(ctx, servicenowsql.BringSyncForwardParams{IntegrationID: id, Minutes: int32(c.IntervalMinutes)}); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.servicenow.update", "integration", id, auditUpdatePayload{auditConfig(c, sec), active,
			in.Password != "" || in.ClientSecret != "" || in.WebhookSecret != "" || in.RemoveWebhook})
	})
}

// Delete cancella un'integrazione con i suoi servizi, incidenti e change letti (gli
// incidenti di Regia nati da una proposta restano: sono di Regia).
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	return s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		name, err := servicenowsql.New(tx).DeleteIntegration(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.servicenow.delete", "integration", id, ghconn.DeletedAudit{Name: name})
	})
}

// GenerateWebhookSecret crea un nuovo segreto del webhook e lo restituisce una volta.
func (s *Service) GenerateWebhookSecret(ctx context.Context, a Actor, id string) (string, error) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	secret := "snwh_" + base64.RawURLEncoding.EncodeToString(b)
	err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		_, prev, err := s.load(ctx, tx, id)
		if err != nil {
			return err
		}
		prev.WebhookSecret = secret
		sealed, err := s.seal(id, prev)
		if err != nil {
			return err
		}
		if err := servicenowsql.New(tx).SetIntegrationSecret(ctx, servicenowsql.SetIntegrationSecretParams{ID: id, SecretEnc: sealed}); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.servicenow.webhook_secret", "integration", id, nil)
	})
	return secret, err
}

// ---------------------------------------------------------------------
// Client e prova di connessione
// ---------------------------------------------------------------------

func (s *Service) httpClient(p ghapi.Policy, ca string, proxy bool) (*http.Client, error) {
	h := sha256.Sum256([]byte(ca))
	key := fmt.Sprintf("%s|%s|%t", p, hex.EncodeToString(h[:8]), proxy)
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.clients[key]; ok {
		return c, nil
	}
	c, err := ghapi.NewHTTPClient(p, ca, s.o.Timeout)
	if err != nil {
		return nil, err
	}
	if proxy {
		if s.o.Proxy == nil {
			return nil, errors.New("l'integrazione usa il proxy, ma l'operatore non l'ha configurato (REGIA_CONNECTOR_PROXY)")
		}
		if c, err = outbound.Via(c, p, s.o.Proxy, s.o.Resolver); err != nil {
			return nil, err
		}
	}
	telemetry.Instrument(c, "servicenow")
	s.clients[key] = c
	return c, nil
}

func (s *Service) client(c Config, sec secrets) (*snapi.Client, error) {
	hc, err := s.httpClient(s.policy(c), c.CACertificate, c.UseProxy)
	if err != nil {
		return nil, err
	}
	return snapi.New(snapi.Options{BaseURL: c.BaseURL, Auth: snapi.Auth(c.Auth), Username: c.Username, Password: sec.Password,
		ClientID: c.ClientID, ClientSecret: sec.ClientSecret, HTTP: hc, MaxWait: s.o.MaxWait, Sleep: s.o.Sleep, Now: s.o.Now})
}

// TestResult è l'esito della prova di connessione.
type TestResult struct {
	OK       bool        `json:"ok"`
	Message  string      `json:"message"`
	Details  []string    `json:"details"`
	Warnings []string    `json:"warnings"`
	Tables   []TableTest `json:"tables"`
}

// TableTest è l'esito della lettura di una tabella.
type TableTest struct {
	Table    string `json:"table"`
	Label    string `json:"label"`
	Readable bool   `json:"readable"`
	Sample   int    `json:"sample"` // record visti (al massimo 5)
	Error    string `json:"error,omitempty"`
}

// Test prova la connessione con la configurazione salvata: autenticazione, poi la lettura
// di incident, change_request e della classe CMDB, una tabella alla volta.
func (s *Service) Test(ctx context.Context, a Actor, id string) (*TestResult, error) {
	var it *Integration
	var sec secrets
	if err := s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, sec, err = s.load(ctx, tx, id)
		return err
	}); err != nil {
		return nil, err
	}
	res := &TestResult{Details: []string{}, Warnings: []string{}, Tables: []TableTest{}}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cl, err := s.client(it.Config, sec)
	if err != nil {
		res.Message = "Connessione non riuscita: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	who := fmt.Sprintf("come «%s» (utente di servizio, Basic)", it.Config.Username)
	if it.Config.Auth == string(snapi.AuthOAuth) {
		who = fmt.Sprintf("con il client OAuth «%s» (client credentials)", it.Config.ClientID)
	}
	if it.Config.UseProxy {
		who += " tramite il proxy " + s.Proxy()
	}
	tables := []struct{ table, label, query string }{
		{"incident", "Incidenti", "priorityIN" + joinInts(it.Config.Priorities)},
		{"change_request", "Change request", ""},
		{it.Config.ServiceClass, "Servizi CMDB (" + it.Config.ServiceClass + ")", it.Config.ServiceFilter},
	}
	for _, t := range tables {
		tt := TableTest{Table: t.table, Label: t.label}
		err := cl.Table(ctx, snapi.Query{Table: t.table, Query: t.query, Fields: []string{"sys_id"}, Limit: 5}, func(map[string]string) (bool, error) {
			tt.Sample++
			return false, nil
		})
		if err != nil {
			tt.Error = err.Error()
			res.Tables = append(res.Tables, tt)
			if st := snapi.StatusOf(err); st == 401 || st == 0 {
				// Credenziali, rete o certificato: inutile provare le altre tabelle.
				res.Message = "Connessione non riuscita: " + err.Error()
				return s.recordTest(ctx, a, id, res)
			}
			continue
		}
		tt.Readable = true
		if tt.Sample == 0 {
			res.Warnings = append(res.Warnings, fmt.Sprintf("«%s» risponde ma non restituisce record: o è vuota, o le ACL di ServiceNow li nascondono all'utente (ServiceNow toglie in silenzio le righe che non si possono leggere).", t.table))
		}
		res.Tables = append(res.Tables, tt)
	}
	var bad []string
	for _, t := range res.Tables {
		if !t.Readable {
			bad = append(bad, t.Table)
		}
	}
	res.Details = append(res.Details,
		"Regia legge soltanto e non può verificare che l'utente non abbia permessi di scrittura: dagli solo ruoli di lettura sulle tabelle usate (con il ruolo snc_read_only, se la tua istanza lo usa, ogni scrittura è bloccata comunque).",
		fmt.Sprintf("Si leggono gli incidenti con priorità %s, le change request e i servizi della classe %s.", joinInts(it.Config.Priorities), it.Config.ServiceClass))
	if len(bad) > 0 {
		res.Message = fmt.Sprintf("Connessione riuscita con %s %s, ma non si leggono: %s.", it.Config.BaseURL, who, strings.Join(bad, ", "))
		return s.recordTest(ctx, a, id, res)
	}
	res.OK = true
	res.Message = fmt.Sprintf("Connessione riuscita con %s %s. Tabelle leggibili: incident, change_request, %s.", it.Config.BaseURL, who, it.Config.ServiceClass)
	return s.recordTest(ctx, a, id, res)
}

func joinInts(v []int) string {
	parts := make([]string, len(v))
	for i, x := range v {
		parts[i] = fmt.Sprint(x)
	}
	return strings.Join(parts, ",")
}

func (s *Service) recordTest(ctx context.Context, a Actor, id string, r *TestResult) (*TestResult, error) {
	err := s.o.DB.InTenant(context.WithoutCancel(ctx), a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.servicenow.test", "integration", id, struct {
			OK bool `json:"ok"`
		}{r.OK})
	})
	return r, err
}

func validID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
				return false
			}
		}
	}
	return true
}
