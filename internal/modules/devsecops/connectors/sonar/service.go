// Package sonar è il connettore SonarQube Server / SonarQube Cloud (ex SonarCloud) di
// DevSecOps, in sola lettura. Regia legge lo stato del quality gate e le metriche principali dei
// progetti Sonar associati alle applicazioni del catalogo; non scrive mai su Sonar.
//
//   - Integrazione (tabella integrations, kind sonar): indirizzo del server, organizzazione (solo
//     SonarQube Cloud), progetti letti (tutti quelli visibili al token, o un elenco di chiavi),
//     ramo (vuoto = principale), intervallo, rete interna, proxy, CA interna. Il token è cifrato
//     con la chiave applicativa e non torna mai (service.go).
//   - Progetti Sonar in connector_repositories, proposti come applicazioni del catalogo (dalla
//     chiave: stesso nome di un servizio della pipeline o di un repository già associato; poi
//     dal nome) e confermati da una persona (projects.go).
//   - Sincronizzazione periodica: elenco dei progetti, poi per ogni progetto associato rami,
//     quality gate con le condizioni e metriche, salvati in code_quality (sync.go).
//   - Lettura per la scheda dell'applicazione (records.go). I fatti per le condizioni e la regola
//     «Qualità del codice» del gate stanno nel modulo devsecops (sonarfacts.go, gate_quality.go),
//     che legge code_quality.
//
// Condivide con gli altri connettori le tabelle generiche (connector_*), la politica SSRF e la
// CA interna (ghapi) e il proxy in uscita (outbound).
package sonar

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
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/outbound"
	"regia/internal/modules/devsecops/connectors/sonar/internal/sonarsql"
	"regia/internal/modules/devsecops/connectors/sonar/sonarapi"
	"regia/internal/platform/audit"
	"regia/internal/platform/db"
	"regia/internal/platform/secretbox"
)

// Kind è il tipo dell'integrazione nella tabella integrations.
const Kind = "sonar"

// Error è un errore da mostrare così com'è (stessa forma degli altri connettori).
type Error = ghconn.Error

// Actor è chi configura o avvia (amministratore del tenant).
type Actor = ghconn.Actor

func invalid(field, msg string) error {
	return &Error{Status: 422, Code: "validation", Field: field, Msg: msg}
}

var (
	// ErrNotFound: l'integrazione SonarQube non esiste nell'organizzazione (404).
	ErrNotFound = &Error{Status: 404, Code: "integration.not_found", Msg: "integrazione inesistente"}
	// ErrProjectNotFound: il progetto Sonar non esiste per questa integrazione (404).
	ErrProjectNotFound = &Error{Status: 404, Code: "sonar.project_not_found", Msg: "progetto Sonar inesistente"}
	// ErrBusy: per questa integrazione c'è già una sincronizzazione in corso (409): non se ne avvia una seconda.
	ErrBusy = &Error{Status: 409, Code: "sync.running", Msg: "una sincronizzazione di questa integrazione è già in corso"}
)

// Options configura il servizio.
type Options struct {
	DB  *db.DB
	Box *secretbox.Box
	// Dev toglie la protezione SSRF (http e indirizzi locali: il finto Sonar).
	Dev bool
	// AllowPrivate è il consenso dell'operatore alle reti interne (REGIA_CONNECTOR_ALLOW_PRIVATE).
	AllowPrivate bool
	// Proxy è il proxy in uscita dell'operatore (REGIA_CONNECTOR_PROXY); nil = nessuno.
	Proxy *url.URL
	// Resolver risolve i nomi per il controllo della destinazione dietro il proxy (test).
	Resolver outbound.Resolver
	Log      *slog.Logger
	// Timeout di una risposta di Sonar (default 30 s).
	Timeout time.Duration
	// MaxWait è l'attesa massima per un limite di velocità (default 60 s).
	MaxWait time.Duration
	Sleep   func(context.Context, time.Duration) error
	Now     func() time.Time
}

// Service gestisce le integrazioni Sonar di tutti i tenant.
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

// MaxProjects è il numero massimo di progetti letti dall'elenco di Sonar per integrazione.
const MaxProjects = 2000

// Config è la configurazione salvata in integrations.config (mai segreti).
type Config struct {
	BaseURL string `json:"base_url"`
	// Cloud: l'indirizzo è di SonarQube Cloud (calcolato, serve l'organizzazione).
	Cloud        bool   `json:"cloud"`
	Organization string `json:"organization,omitempty"`
	// ProjectKeys: vuoto = tutti i progetti visibili al token (fino a MaxProjects).
	ProjectKeys []string `json:"project_keys"`
	// Branch: vuoto = il ramo principale di ogni progetto.
	Branch          string `json:"branch,omitempty"`
	IntervalMinutes int    `json:"interval_minutes"`
	PrivateNetwork  bool   `json:"private_network,omitempty"`
	UseProxy        bool   `json:"use_proxy,omitempty"`
	CACertificate   string `json:"ca_certificate,omitempty"`
}

type secrets struct {
	Token string `json:"token,omitempty"`
}

func secretContext(id string) string { return "integration:" + id }

// Input crea o modifica un'integrazione. Il token: assente o vuoto = invariato.
type Input struct {
	Name            string   `json:"name"`
	Active          *bool    `json:"active"`
	BaseURL         string   `json:"base_url"`
	Organization    string   `json:"organization"`
	Token           string   `json:"token"`
	ProjectKeys     []string `json:"project_keys"`
	Branch          string   `json:"branch"`
	IntervalMinutes int      `json:"interval_minutes"`
	PrivateNetwork  bool     `json:"private_network"`
	UseProxy        bool     `json:"use_proxy"`
	CACertificate   string   `json:"ca_certificate"`
}

var (
	// Chiavi dei progetti: lettere, cifre, - _ . : (e / per chi ne usa).
	keyRe = regexp.MustCompile(`^[A-Za-z0-9_.:/-]{1,400}$`)
	orgRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,254}$`)
	// Rami: niente spazi né caratteri che git non ammette.
	branchRe = regexp.MustCompile(`^[^\s~^:?*\[\\]{1,255}$`)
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

// Integration è un'integrazione come appare nella configurazione (mai il token).
type Integration struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Active   bool              `json:"active"`
	Config   Config            `json:"config"`
	HasToken bool              `json:"has_token"`
	Projects ghconn.RepoCounts `json:"projects"`
	Records  RecordCounts      `json:"records"`
	Sync     SyncState         `json:"sync"`
	// CreatedAt e UpdatedAt.
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// RecordCounts sono i numeri dei dati letti.
type RecordCounts struct {
	Read    int `json:"read"`    // progetti con una lettura del quality gate
	Failing int `json:"failing"` // con il quality gate fallito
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

// List elenca le integrazioni Sonar del tenant.
func (s *Service) List(ctx context.Context, tenantID string) ([]Integration, error) {
	out := []Integration{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := sonarsql.New(tx).Integrations(ctx, nil)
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
	rows, err := sonarsql.New(tx).Integrations(ctx, &id)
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

// Create crea un'integrazione Sonar.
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
		q := sonarsql.New(tx)
		n, err := q.CountIntegrations(ctx)
		if err != nil {
			return err
		}
		if n >= 5 {
			return invalid("name", "al massimo 5 integrazioni Sonar per organizzazione")
		}
		if err := q.InsertIntegration(ctx, sonarsql.InsertIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		if err := q.InsertSyncState(ctx, id); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.sonar.create", "integration", id, auditConfig(c))
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

// Update modifica un'integrazione; il token non indicato resta. Se cambia il ramo, le letture
// salvate si cancellano: la prossima sincronizzazione legge il ramo nuovo.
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
		q := sonarsql.New(tx)
		if err := q.UpdateIntegration(ctx, sonarsql.UpdateIntegrationParams{ID: id, Name: in.Name, Config: cfg, SecretEnc: sealed, Active: active}); err != nil {
			return err
		}
		// L'intervallo è validato fra 10 e 1440 minuti da clean.
		if err := q.BringSyncForward(ctx, sonarsql.BringSyncForwardParams{IntegrationID: id, Minutes: int32(c.IntervalMinutes)}); err != nil {
			return err
		}
		reset := cur.Config.Branch != c.Branch || cur.Config.BaseURL != c.BaseURL || cur.Config.Organization != c.Organization
		if reset {
			if err := q.DeleteQualities(ctx, id); err != nil {
				return err
			}
		}
		return audited(ctx, tx, a, "devsecops.sonar.update", "integration", id, auditUpdatePayload{auditConfig(c), active,
			strings.TrimSpace(in.Token) != "", reset})
	})
}

// Delete cancella un'integrazione con i progetti e le letture.
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	return s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		name, err := sonarsql.New(tx).DeleteIntegration(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.sonar.delete", "integration", id, ghconn.DeletedAudit{Name: name})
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

func (s *Service) client(c Config, sec secrets) (*sonarapi.Client, error) {
	hc, err := s.httpClient(s.policy(c), c.CACertificate, c.UseProxy)
	if err != nil {
		return nil, err
	}
	// L'organizzazione serve su SonarQube Cloud; su SonarQube Server si lascia vuota.
	return sonarapi.New(sonarapi.Options{BaseURL: c.BaseURL, Token: sec.Token, Organization: c.Organization, HTTP: hc, MaxWait: s.o.MaxWait, Sleep: s.o.Sleep, Now: s.o.Now})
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
