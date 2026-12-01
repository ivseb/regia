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
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	ghconn "regia/internal/modules/devsecops/connectors/github"
	"regia/internal/modules/devsecops/connectors/github/ghapi"
	"regia/internal/modules/devsecops/connectors/outbound"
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
	ErrNotFound        = &Error{Status: 404, Code: "integration.not_found", Msg: "integrazione inesistente"}
	ErrProjectNotFound = &Error{Status: 404, Code: "sonar.project_not_found", Msg: "progetto Sonar inesistente"}
	ErrBusy            = &Error{Status: 409, Code: "sync.running", Msg: "una sincronizzazione di questa integrazione è già in corso"}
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

func (s *Service) clean(in *Input, prev secrets) (Config, secrets, error) {
	in.Name = strings.Join(strings.Fields(in.Name), " ")
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 80 {
		return Config{}, prev, invalid("name", "serve un nome (al massimo 80 caratteri)")
	}
	c := Config{Organization: strings.TrimSpace(in.Organization), Branch: strings.TrimSpace(in.Branch), IntervalMinutes: in.IntervalMinutes,
		PrivateNetwork: in.PrivateNetwork, UseProxy: in.UseProxy, CACertificate: strings.TrimSpace(in.CACertificate)}
	if c.PrivateNetwork && !s.AllowPrivate() {
		return c, prev, invalid("private_network", "l'operatore non ha consentito le reti interne ai connettori (REGIA_CONNECTOR_ALLOW_PRIVATE)")
	}
	if c.UseProxy && s.o.Proxy == nil {
		return c, prev, invalid("use_proxy", "l'operatore non ha configurato il proxy in uscita (REGIA_CONNECTOR_PROXY)")
	}
	base, err := sonarapi.NormalizeBaseURL(in.BaseURL, s.policy(c))
	if err != nil {
		return c, prev, invalid("base_url", err.Error())
	}
	c.BaseURL = base
	c.Cloud = sonarapi.IsCloud(base)
	if c.Cloud {
		if !orgRe.MatchString(c.Organization) {
			return c, prev, invalid("organization", "su SonarQube Cloud serve la chiave dell'organizzazione (si vede in My Account → Organizations)")
		}
	} else if c.Organization != "" && !orgRe.MatchString(c.Organization) {
		return c, prev, invalid("organization", "chiave dell'organizzazione non valida")
	}
	c.ProjectKeys = []string{}
	seen := map[string]bool{}
	for _, k := range in.ProjectKeys {
		if k = strings.TrimSpace(k); k == "" || seen[k] {
			continue
		}
		if !keyRe.MatchString(k) {
			return c, prev, invalid("project_keys", fmt.Sprintf("chiave di progetto non valida: «%s» (lettere, cifre e - _ . :)", truncate(k, 60)))
		}
		seen[k] = true
		c.ProjectKeys = append(c.ProjectKeys, k)
	}
	if len(c.ProjectKeys) > 500 {
		return c, prev, invalid("project_keys", "al massimo 500 progetti indicati per chiave: per di più lascia vuoto e Regia legge tutti quelli visibili al token")
	}
	if c.Branch != "" && !branchRe.MatchString(c.Branch) {
		return c, prev, invalid("branch", "nome del ramo non valido")
	}
	if c.IntervalMinutes == 0 {
		c.IntervalMinutes = 60
	}
	if c.IntervalMinutes < 10 || c.IntervalMinutes > 1440 {
		return c, prev, invalid("interval_minutes", "intervallo tra 10 minuti e 24 ore")
	}
	if c.CACertificate != "" {
		if len(c.CACertificate) > 20000 {
			return c, prev, invalid("ca_certificate", "certificato troppo lungo")
		}
		if _, err := ghapi.NewHTTPClient(ghapi.Public, c.CACertificate, time.Second); err != nil {
			return c, prev, invalid("ca_certificate", err.Error())
		}
	}
	sec := prev
	if t := strings.TrimSpace(in.Token); t != "" {
		if len(t) > 500 || strings.ContainsAny(t, " \n\r\t") {
			return c, prev, invalid("token", "token non valido")
		}
		sec.Token = t
	}
	if sec.Token == "" {
		return c, prev, invalid("token", "serve il token di un utente con il permesso «Browse» sui progetti (My Account → Security)")
	}
	return c, sec, nil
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

func audited(ctx context.Context, tx pgx.Tx, a Actor, action, entityType, id string, payload map[string]any) error {
	return audit.Append(ctx, tx, audit.Event{Action: action, EntityType: entityType, EntityID: id, Payload: payload,
		ActorAccountID: a.AccountID, ActorMemberID: a.MemberID, IP: a.IP})
}

const selectIntegration = `
	select i.id, i.name, i.active, i.config, i.secret_enc, i.created_at, i.updated_at,
	  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null),
	  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'confirmed'),
	  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'suggested'),
	  (select count(*) from connector_repositories r where r.integration_id = i.id and r.missing_since is null and r.mapping_status = 'ignored'),
	  (select count(*) from code_quality q where q.integration_id = i.id),
	  (select count(*) from code_quality q where q.integration_id = i.id and q.gate_status = 'error'),
	  st.next_run_at, coalesce(st.lease_until > now(), false), st.last_started_at, st.last_finished_at, st.last_status, st.last_error
	from integrations i
	left join connector_sync_state st on st.tenant_id = i.tenant_id and st.integration_id = i.id
	where i.kind = 'sonar'`

func (s *Service) scanIntegration(row pgx.Row) (*Integration, secrets, error) {
	var it Integration
	var cfg, sealed []byte
	err := row.Scan(&it.ID, &it.Name, &it.Active, &cfg, &sealed, &it.CreatedAt, &it.UpdatedAt,
		&it.Projects.Total, &it.Projects.Confirmed, &it.Projects.Suggested, &it.Projects.Ignored,
		&it.Records.Read, &it.Records.Failing,
		&it.Sync.NextRunAt, &it.Sync.Running, &it.Sync.LastStartedAt, &it.Sync.LastFinishedAt, &it.Sync.LastStatus, &it.Sync.LastError)
	if err != nil {
		return nil, secrets{}, err
	}
	_ = json.Unmarshal(cfg, &it.Config)
	if it.Config.ProjectKeys == nil {
		it.Config.ProjectKeys = []string{}
	}
	var sec secrets
	if len(sealed) > 0 {
		plain, err := s.o.Box.Open(sealed, secretContext(it.ID))
		if err != nil {
			return nil, secrets{}, fmt.Errorf("segreti dell'integrazione %s: %w", it.ID, err)
		}
		_ = json.Unmarshal(plain, &sec)
	}
	it.HasToken = sec.Token != ""
	return &it, sec, nil
}

// List elenca le integrazioni Sonar del tenant.
func (s *Service) List(ctx context.Context, tenantID string) ([]Integration, error) {
	out := []Integration{}
	err := s.o.DB.InTenant(ctx, tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, selectIntegration+" order by lower(i.name), i.created_at")
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			it, _, err := s.scanIntegration(rows)
			if err != nil {
				return err
			}
			out = append(out, *it)
		}
		return rows.Err()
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
	it, sec, err := s.scanIntegration(tx.QueryRow(ctx, selectIntegration+" and i.id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, secrets{}, ErrNotFound
	}
	return it, sec, err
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
		var n int
		if err := tx.QueryRow(ctx, "select count(*) from integrations where kind = 'sonar'").Scan(&n); err != nil {
			return err
		}
		if n >= 5 {
			return invalid("name", "al massimo 5 integrazioni Sonar per organizzazione")
		}
		if _, err := tx.Exec(ctx, `insert into integrations (tenant_id, id, kind, name, config, secret_enc, active)
			values (app_tenant(), $1, 'sonar', $2, $3, $4, $5)`, id, in.Name, cfg, sealed, active); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `insert into connector_sync_state (tenant_id, integration_id) values (app_tenant(), $1)`, id); err != nil {
			return err
		}
		return audited(ctx, tx, a, "devsecops.sonar.create", "integration", id, auditConfig(c))
	})
	if err != nil {
		return "", err
	}
	return id, nil
}

func auditConfig(c Config) map[string]any {
	return map[string]any{"base_url": c.BaseURL, "cloud": c.Cloud, "organization": c.Organization, "project_keys": len(c.ProjectKeys),
		"branch": c.Branch, "interval_minutes": c.IntervalMinutes, "private_network": c.PrivateNetwork, "use_proxy": c.UseProxy,
		"ca": c.CACertificate != ""}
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
		if _, err := tx.Exec(ctx, `update integrations set name = $2, config = $3, secret_enc = $4, active = $5, updated_at = now() where id = $1`,
			id, in.Name, cfg, sealed, active); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update connector_sync_state set next_run_at = least(next_run_at, now() + make_interval(mins => $2)) where integration_id = $1`,
			id, c.IntervalMinutes); err != nil {
			return err
		}
		reset := cur.Config.Branch != c.Branch || cur.Config.BaseURL != c.BaseURL || cur.Config.Organization != c.Organization
		if reset {
			if _, err := tx.Exec(ctx, "delete from code_quality where integration_id = $1", id); err != nil {
				return err
			}
		}
		p := auditConfig(c)
		p["active"] = active
		p["token_changed"] = strings.TrimSpace(in.Token) != ""
		p["readings_reset"] = reset
		return audited(ctx, tx, a, "devsecops.sonar.update", "integration", id, p)
	})
}

// Delete cancella un'integrazione con i progetti e le letture.
func (s *Service) Delete(ctx context.Context, a Actor, id string) error {
	if !validID(id) {
		return ErrNotFound
	}
	return s.o.DB.InTenant(ctx, a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "delete from integrations where id = $1 and kind = 'sonar'", id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return audited(ctx, tx, a, "devsecops.sonar.delete", "integration", id, nil)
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

// TestResult è l'esito della prova di connessione.
type TestResult struct {
	OK       bool          `json:"ok"`
	Message  string        `json:"message"`
	Version  string        `json:"version,omitempty"`
	Visible  int           `json:"visible"` // progetti visibili al token
	Details  []string      `json:"details"`
	Warnings []string      `json:"warnings"`
	Projects []ProjectTest `json:"projects"`
}

// ProjectTest è l'esito della lettura di un progetto.
type ProjectTest struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Readable bool   `json:"readable"`
	Gate     string `json:"gate,omitempty"` // ok | warn | error | none
	Error    string `json:"error,omitempty"`
}

// MaxTestProjects è il numero massimo di progetti letti dalla prova.
const MaxTestProjects = 10

// Test prova la connessione con la configurazione salvata: il token, l'elenco dei progetti
// visibili (con l'organizzazione su Cloud), poi il quality gate di alcuni progetti (quelli
// indicati per chiave, o i primi visibili).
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
	res := &TestResult{Details: []string{}, Warnings: []string{}, Projects: []ProjectTest{}}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	cl, err := s.client(it.Config, sec)
	if err != nil {
		res.Message = "Connessione non riuscita: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	if err := cl.Validate(ctx); err != nil {
		res.Message = "Connessione non riuscita: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	via := ""
	if it.Config.UseProxy {
		via = " tramite il proxy " + s.Proxy()
	}
	if cl.Basic() {
		res.Details = append(res.Details, "Il server accetta il token solo come utente di Basic, il modo di SonarQube 9.x: funziona, ma dalla 10.0 si usa «Authorization: Bearer».")
	}
	if !it.Config.Cloud {
		res.Version = cl.Version(ctx)
	}
	list, total, err := cl.Projects(ctx, MaxProjects)
	if err != nil {
		res.Message = "Token accettato, ma l'elenco dei progetti non si legge: " + err.Error()
		return s.recordTest(ctx, a, id, res)
	}
	res.Visible = total
	names := map[string]string{}
	for _, p := range list {
		names[p.Key] = p.Name
	}
	var sample []sonarapi.Project
	if len(it.Config.ProjectKeys) > 0 {
		for _, k := range it.Config.ProjectKeys {
			if len(sample) >= MaxTestProjects {
				break
			}
			n := names[k]
			if n == "" {
				n = k
			}
			sample = append(sample, sonarapi.Project{Key: k, Name: n})
		}
	} else {
		sample = list[:min(len(list), MaxTestProjects)]
	}
	if total == 0 {
		res.Warnings = append(res.Warnings, "Il token non vede nessun progetto: dai all'utente il permesso «Browse» sui progetti da leggere.")
	}
	allOK := true
	for _, p := range sample {
		pt := ProjectTest{Key: p.Key, Name: p.Name}
		g, err := cl.QualityGate(ctx, p.Key, it.Config.Branch)
		if err != nil {
			pt.Error = err.Error()
			allOK = false
			res.Projects = append(res.Projects, pt)
			if sonarapi.StatusOf(err) == 0 {
				res.Message = "Connessione non riuscita: " + err.Error()
				return s.recordTest(ctx, a, id, res)
			}
			continue
		}
		pt.Readable, pt.Gate = true, strings.ToLower(g.Status)
		if pt.Gate == "none" {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s: nessun quality gate calcolato (progetto mai analizzato, o senza gate assegnato).", p.Key))
		}
		res.Projects = append(res.Projects, pt)
	}
	res.Details = append(res.Details,
		"Regia legge soltanto (solo richieste GET) e non può verificare che il token non abbia altri permessi: usa un utente tecnico con il solo «Browse» sui progetti.",
		"Si leggono soltanto i progetti associati a un'applicazione: quality gate con le condizioni, metriche principali e data dell'ultima analisi.")
	if it.Config.Branch != "" {
		res.Details = append(res.Details, "Si legge il ramo «"+it.Config.Branch+"» di ogni progetto, invece del principale.")
	}
	where := it.Config.BaseURL
	if it.Config.Organization != "" {
		where += " (organizzazione " + it.Config.Organization + ")"
	}
	if !allOK {
		res.Message = fmt.Sprintf("Accesso riuscito a %s%s, ma alcuni progetti non si leggono.", where, via)
		return s.recordTest(ctx, a, id, res)
	}
	res.OK = true
	res.Message = fmt.Sprintf("Connessione riuscita con %s%s. Progetti visibili al token: %d.", where, via, total)
	return s.recordTest(ctx, a, id, res)
}

func (s *Service) recordTest(ctx context.Context, a Actor, id string, r *TestResult) (*TestResult, error) {
	err := s.o.DB.InTenant(context.WithoutCancel(ctx), a.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return audited(ctx, tx, a, "devsecops.sonar.test", "integration", id, map[string]any{"ok": r.OK, "visible": r.Visible})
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

func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
