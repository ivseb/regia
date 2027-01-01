// Package alm è il connettore OpenText ALM/Quality Center di DevSecOps, in sola lettura. È il
// primo passo per sostituire ALM per gradi: oggi Regia legge i test da ALM; poi verranno il test
// management nativo e la migrazione dello storico, che useranno le stesse tabelle dei test
// (test_sets, test_set_items, test_runs, test_defects, con origin).
//
//   - Integrazione (tabella integrations, kind alm): indirizzo di qcbin, autenticazione (API key
//     oppure utente di servizio), progetti letti (dominio e progetto), dove sta il numero di
//     change (campo del test set, nome del test set, campo del ciclo o della release), come si
//     riconosce l'applicazione (progetto, cartella del Test Lab o campo del test set), stati
//     chiusi dei difetti, fuso orario del server, intervallo, rete interna, proxy, CA interna.
//     I segreti sono cifrati con la chiave applicativa e non tornano mai (service.go).
//   - Unità ALM (progetto, cartella o valore del campo) proposte come applicazioni del
//     catalogo e confermate da una persona (units.go).
//   - Sincronizzazione incrementale con cursori su last-modified per progetto ed entità:
//     release e cicli, test set, istanze di test, esecuzioni, difetti con i loro link (sync.go).
//   - Test set letti, con i numeri per stato (records.go).
//
// Regia non scrive mai su ALM. Condivide con gli altri connettori le tabelle generiche
// (connector_*), la politica SSRF e la CA interna (ghapi) e il proxy in uscita (outbound).
package alm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/modules/devsecops/connectors/alm/almapi"
	"regia/internal/modules/devsecops/connectors/alm/internal/almsql"
	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/outbound"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
)

// Kind è il tipo dell'integrazione nella tabella integrations.
const Kind = "alm"

// Error è un errore da mostrare così com'è (stessa forma degli altri connettori).
type Error = ghconn.Error

// Actor è chi configura o avvia (amministratore del tenant).
type Actor = ghconn.Actor

func invalid(field, msg string) error {
	return &Error{Status: 422, Code: "validation", Field: field, Msg: msg}
}

var (
	// ErrNotFound: l'integrazione ALM non esiste nell'organizzazione (404).
	ErrNotFound = &Error{Status: 404, Code: "integration.not_found", Msg: "integrazione inesistente"}
	// ErrUnitNotFound: l'unità ALM (dominio e progetto) non esiste per questa integrazione (404).
	ErrUnitNotFound = &Error{Status: 404, Code: "alm.unit_not_found", Msg: "unità ALM inesistente"}
	// ErrBusy: per questa integrazione c'è già una sincronizzazione in corso (409): non se ne avvia una seconda.
	ErrBusy = &Error{Status: 409, Code: "sync.running", Msg: "una sincronizzazione di questa integrazione è già in corso"}
)

// Options configura il servizio.
type Options struct {
	DB  *db.DB
	Box *secretbox.Box
	// Dev toglie la protezione SSRF (http e indirizzi locali: il finto ALM).
	Dev bool
	// AllowPrivate è il consenso dell'operatore alle reti interne (REGIA_CONNECTOR_ALLOW_PRIVATE).
	AllowPrivate bool
	// Proxy è il proxy in uscita dell'operatore (REGIA_CONNECTOR_PROXY); nil = nessuno.
	Proxy *url.URL
	// Resolver risolve i nomi per il controllo della destinazione dietro il proxy (test).
	Resolver outbound.Resolver
	Log      *slog.Logger
	// Timeout di una risposta di ALM (default 60 s: le pagine di esecuzioni sono lente).
	Timeout time.Duration
	// MaxWait è l'attesa massima per un limite di velocità (default 60 s).
	MaxWait time.Duration
	Sleep   func(context.Context, time.Duration) error
	Now     func() time.Time
}

// Service gestisce le integrazioni ALM di tutti i tenant.
type Service struct {
	o       Options
	mu      sync.Mutex
	clients map[string]*http.Client
	wg      sync.WaitGroup
}

// New crea il servizio. Senza indicazioni usa una chiave dei segreti casuale (valida solo per il processo), il log predefinito e 60 s di attesa per risposta di ALM.
func New(o Options) *Service {
	if o.Box == nil {
		o.Box = secretbox.Random()
	}
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Timeout == 0 {
		o.Timeout = 60 * time.Second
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

// Dove sta il numero di change.
const (
	ChangeTestSetField = "test_set_field" // un campo del test set (predefinito: user-01)
	ChangeTestSetName  = "test_set_name"  // dentro il nome del test set
	ChangeCycleField   = "cycle_field"    // un campo del ciclo (release-cycle)
	ChangeReleaseField = "release_field"  // un campo della release
)

// Come si riconosce l'applicazione.
const (
	AppProject      = "project"        // un progetto ALM = un'applicazione (predefinito)
	AppFolder       = "folder"         // cartella di primo livello del Test Lab
	AppTestSetField = "test_set_field" // un campo del test set con il codice o il nome
)

// DefaultChangePattern riconosce un numero di change dentro un testo (CHG0045120, RFC123456…).
const DefaultChangePattern = `[A-Za-z]{2,10}[0-9]{4,12}`

// DefaultChangeField è il campo utente predefinito del test set con il numero di change.
const DefaultChangeField = "user-01"

// Project è un progetto ALM letto dall'integrazione.
type Project struct {
	Domain  string `json:"domain"`
	Project string `json:"project"`
}

func (p Project) key() string { return p.Domain + "/" + p.Project }

// Config è la configurazione salvata in integrations.config (mai segreti).
type Config struct {
	BaseURL         string    `json:"base_url"`
	Auth            string    `json:"auth"` // apikey | user
	Username        string    `json:"username,omitempty"`
	ClientID        string    `json:"client_id,omitempty"`
	Projects        []Project `json:"projects"`
	ChangeSource    string    `json:"change_source"`
	ChangeField     string    `json:"change_field,omitempty"`
	ChangePattern   string    `json:"change_pattern"`
	AppSource       string    `json:"app_source"`
	AppField        string    `json:"app_field,omitempty"`
	DefectClosed    []string  `json:"defect_closed"`
	KeepTester      bool      `json:"keep_tester,omitempty"`
	Timezone        string    `json:"timezone"`
	LookbackDays    int       `json:"lookback_days"`
	IntervalMinutes int       `json:"interval_minutes"`
	PrivateNetwork  bool      `json:"private_network,omitempty"`
	UseProxy        bool      `json:"use_proxy,omitempty"`
	CACertificate   string    `json:"ca_certificate,omitempty"`
}

type secrets struct {
	Password     string `json:"password,omitempty"`
	ClientSecret string `json:"client_secret,omitempty"`
}

func secretContext(id string) string { return "integration:" + id }

// Input crea o modifica un'integrazione. I segreti: assenti o vuoti = invariati.
type Input struct {
	Name            string    `json:"name"`
	Active          *bool     `json:"active"`
	BaseURL         string    `json:"base_url"`
	Auth            string    `json:"auth"`
	Username        string    `json:"username"`
	Password        string    `json:"password"`
	ClientID        string    `json:"client_id"`
	ClientSecret    string    `json:"client_secret"`
	Projects        []Project `json:"projects"`
	ChangeSource    string    `json:"change_source"`
	ChangeField     string    `json:"change_field"`
	ChangePattern   string    `json:"change_pattern"`
	AppSource       string    `json:"app_source"`
	AppField        string    `json:"app_field"`
	DefectClosed    []string  `json:"defect_closed"`
	KeepTester      bool      `json:"keep_tester"`
	Timezone        string    `json:"timezone"`
	LookbackDays    int       `json:"lookback_days"`
	IntervalMinutes int       `json:"interval_minutes"`
	PrivateNetwork  bool      `json:"private_network"`
	UseProxy        bool      `json:"use_proxy"`
	CACertificate   string    `json:"ca_certificate"`
}

var (
	// Nomi di campo di ALM: user-01, user-template-03, name, status…
	fieldRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,59}$`)
	// Domini e progetti: lettere, cifre, trattino basso, trattino, punto e spazio.
	nameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_. -]{0,99}$`)
	userRe = regexp.MustCompile(`^[^\s:<>&]{1,100}$`)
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
	ID              string            `json:"id"`
	Name            string            `json:"name"`
	Active          bool              `json:"active"`
	Config          Config            `json:"config"`
	HasPassword     bool              `json:"has_password"`
	HasClientSecret bool              `json:"has_client_secret"`
	Units           ghconn.RepoCounts `json:"units"`
	Records         RecordCounts      `json:"records"`
	Sync            SyncState         `json:"sync"`
	CreatedAt       time.Time         `json:"created_at"`
	UpdatedAt       time.Time         `json:"updated_at"`
}

// RecordCounts sono i numeri dei dati letti.
type RecordCounts struct {
	TestSets int `json:"test_sets"`
	Linked   int `json:"linked"` // test set con un numero di change
	Runs     int `json:"runs"`
	Defects  int `json:"defects"`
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

func (s *Service) integrationOf(r almsql.IntegrationsRow) (*Integration, secrets, error) {
	it := Integration{ID: r.ID, Name: r.Name, Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		Units:   ghconn.RepoCounts{Total: int(r.UnitsTotal), Confirmed: int(r.UnitsConfirmed), Suggested: int(r.UnitsSuggested), Ignored: int(r.UnitsIgnored)},
		Records: RecordCounts{TestSets: int(r.TestSets), Linked: int(r.TestSetsLinked), Runs: int(r.Runs), Defects: int(r.Defects)},
		Sync: SyncState{NextRunAt: r.NextRunAt, Running: r.Running, LastStartedAt: r.LastStartedAt, LastFinishedAt: r.LastFinishedAt,
			LastStatus: r.LastStatus, LastError: r.LastError}}
	sealed := r.SecretEnc
	_ = json.Unmarshal(r.Config, &it.Config)
	if it.Config.Projects == nil {
		it.Config.Projects = []Project{}
	}
	if it.Config.DefectClosed == nil {
		it.Config.DefectClosed = []string{}
	}
	var sec secrets
	if len(sealed) > 0 {
		plain, err := s.o.Box.Open(sealed, secretContext(it.ID))
		if err != nil {
			return nil, secrets{}, fmt.Errorf("segreti dell'integrazione %s: %w", it.ID, err)
		}
		_ = json.Unmarshal(plain, &sec)
	}
	it.HasPassword, it.HasClientSecret = sec.Password != "", sec.ClientSecret != ""
	return &it, sec, nil
}

// List elenca le integrazioni ALM del tenant.
func (s *Service) List(ctx context.Context, tenantID string) ([]Integration, error) {
	out := []Integration{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := almsql.New(tx).Integrations(ctx, nil)
		if err != nil {
			return err
		}
		for _, r := range rows {
			it, _, err := s.integrationOf(r)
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
	rows, err := almsql.New(tx).Integrations(ctx, &id)
	if err != nil {
		return nil, secrets{}, err
	}
	if len(rows) == 0 {
		return nil, secrets{}, ErrNotFound
	}
	return s.integrationOf(rows[0])
}

func (s *Service) seal(id string, sec secrets) ([]byte, error) {
	b, _ := json.Marshal(sec)
	return s.o.Box.Seal(b, secretContext(id))
}

// Create crea un'integrazione ALM.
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
		q := almsql.New(tx)
		n, err := q.CountIntegrations(ctx)
		if err != nil {
			return err
		}
		if n >= 5 {
			return invalid("name", "al massimo 5 integrazioni ALM per organizzazione")
		}
		if err := q.InsertIntegration(ctx, almsql.InsertIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		if err := q.InsertSyncState(ctx, id); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.alm.create", "integration", id, auditConfig(c))
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func auditConfig(c Config) configAudit {
	projects := make([]string, len(c.Projects))
	for i, p := range c.Projects {
		projects[i] = p.key()
	}
	return configAudit{BaseURL: c.BaseURL, Auth: c.Auth, Username: c.Username, ClientID: c.ClientID, Projects: projects,
		ChangeSource: c.ChangeSource, ChangeField: c.ChangeField, ChangePattern: c.ChangePattern, AppSource: c.AppSource,
		AppField: c.AppField, DefectClosed: c.DefectClosed, KeepTester: c.KeepTester, Timezone: c.Timezone,
		LookbackDays: c.LookbackDays, IntervalMinutes: c.IntervalMinutes, PrivateNetwork: c.PrivateNetwork,
		UseProxy: c.UseProxy, CA: c.CACertificate != ""}
}

// Update modifica un'integrazione; i segreti non indicati restano. Se cambia dove sta il
// numero di change o come si riconosce l'applicazione, i cursori ripartono: la prossima
// lettura rilegge la finestra iniziale con la regola nuova.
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
		q := almsql.New(tx)
		if err := q.UpdateIntegration(ctx, almsql.UpdateIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		o := cur.Config
		reset := o.ChangeSource != c.ChangeSource || o.ChangeField != c.ChangeField || o.ChangePattern != c.ChangePattern ||
			o.AppSource != c.AppSource || o.AppField != c.AppField || o.KeepTester != c.KeepTester || o.Timezone != c.Timezone
		if err := q.RescheduleSync(ctx, almsql.RescheduleSyncParams{IntegrationID: id, IntervalMinutes: int32(c.IntervalMinutes), ResetCursors: reset}); err != nil {
			return err
		}
		if !slices.Equal(o.DefectClosed, c.DefectClosed) {
			// Gli stati chiusi valgono subito anche per i difetti già letti.
			if err := q.ReopenDefects(ctx, almsql.ReopenDefectsParams{IntegrationID: id, Closed: lowerAll(c.DefectClosed)}); err != nil {
				return err
			}
		}
		if !c.KeepTester {
			if err := q.ClearTesters(ctx, id); err != nil {
				return err
			}
		}
		return audited(ctx, tx, a, "devsecops.alm.update", "integration", id, updateAudit{configAudit: auditConfig(c), Active: active,
			SecretsChanged: in.Password != "" || in.ClientSecret != "", CursorsReset: reset})
	})
}

// Delete cancella un'integrazione con le unità, i test set, le esecuzioni e i difetti letti.
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	return s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		name, err := almsql.New(tx).DeleteIntegration(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.alm.delete", "integration", id, ghconn.DeletedAudit{Name: name})
	})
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
	s.clients[key] = c
	return c, nil
}

func (s *Service) client(c Config, sec secrets) (*almapi.Client, error) {
	hc, err := s.httpClient(s.policy(c), c.CACertificate, c.UseProxy)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		loc = time.UTC
	}
	return almapi.New(almapi.Options{BaseURL: c.BaseURL, Auth: almapi.Auth(c.Auth), Username: c.Username, Password: sec.Password,
		ClientID: c.ClientID, ClientSecret: sec.ClientSecret, HTTP: hc, Location: loc, MaxWait: s.o.MaxWait, Sleep: s.o.Sleep, Now: s.o.Now})
}

// Session apre una sessione in sola lettura con la configurazione salvata dell'integrazione,
// per la migrazione dello storico verso la gestione dei test di Regia. Il chiamante la chiude
// con Logout: una sessione aperta occupa una licenza di ALM.
func (s *Service) Session(ctx context.Context, tenantID, id string) (*almapi.Client, Config, error) {
	var it *Integration
	var sec secrets
	if err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		it, sec, err = s.load(ctx, tx, id)
		return err
	}); err != nil {
		return nil, Config{}, err
	}
	cl, err := s.client(it.Config, sec)
	if err != nil {
		return nil, it.Config, err
	}
	if err := cl.Login(ctx); err != nil {
		return nil, it.Config, err
	}
	return cl, it.Config, nil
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
