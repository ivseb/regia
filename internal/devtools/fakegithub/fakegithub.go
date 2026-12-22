//go:build devtools

// Package fakegithub è un finto GitHub (API REST) per i test e per lo sviluppo
// (regia dev fake-github). Copre solo le chiamate che usa il connettore di Regia:
// GitHub App (JWT RS256 verificato con la chiave pubblica, token di installazione con
// scadenza), token personali, organizzazioni e repository con paginazione, Release con
// allegati (download con redirect), Deployments API, check run, contenuti dei file,
// limiti di velocità (primari e secondari, simulabili). I dati sono inventati.
package fakegithub

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Server è lo stato del finto GitHub.
type Server struct {
	mu sync.Mutex

	// BasePath è il prefisso dell'API: "" come api.github.com, "/api/v3" come GHES.
	BasePath string
	// Enterprise, se valorizzato, è la versione dichiarata in X-GitHub-Enterprise-Version.
	Enterprise string
	// NoActions: l'elenco dei workflow risponde 403, come con un token senza il permesso «Actions».
	NoActions bool

	AppID          string
	AppName        string
	InstallationID string
	Key            *rsa.PrivateKey
	TokenTTL       time.Duration
	// PATs sono i token personali accettati.
	PATs map[string]bool
	// PATLogins: l'utente di un token personale (GET /user e /user/repos); un token senza
	// utente, come quello di una installazione, riceve 403 su /user.
	PATLogins map[string]string
	// Permissions dell'installazione (prova di connessione).
	Permissions map[string]string

	// Limiti di velocità: Limit richieste per finestra di ResetEvery.
	Limit      int
	ResetEvery time.Duration
	remaining  int
	resetAt    time.Time

	Now func() time.Time

	owners map[string]string // login → Organization | User
	repos  map[string]*Repo  // org/nome
	tokens map[string]time.Time
	// Le App create con il manifest (apps.go) e i permessi dei loro token di installazione.
	extra      map[string]*ExtraApp
	codes      map[string]string
	tokenPerms map[string]map[string]string
	dispatches []Dispatch
	issued     int
	nextID     int64
	requests   []string
	failNext   []injected
}

type injected struct {
	prefix     string
	status     int
	retryAfter int
}

// Repo è un repository del finto GitHub.
type Repo struct {
	ID            int64
	Owner, Name   string
	DefaultBranch string
	Private       bool
	Archived      bool
	Description   string
	Releases      []*Release // dalla più vecchia alla più recente
	Deployments   []*Deployment
	Checks        map[string][]*CheckRun // sha → check run
	Branches      map[string]string      // branch → sha
	Pulls         []*PullRequest
	Files         map[string]map[string][]byte
	FileCommits   map[string]time.Time // branch\x00path → ultimo commit
	Commits       []*Commit            // commit con messaggio e file cambiati (AddCommit), dal più recente
	Workflows     []*Workflow          // workflow di GitHub Actions (AddWorkflow)
	Tags          []*TagRef            // tag (AddTag e quelli delle Release), dal più recente
}

// TagRef è un tag con il commit a cui punta.
type TagRef struct {
	Name, SHA string
}

// Release è una release del finto GitHub, con il tag, il commit di destinazione (Target), l'autore, gli asset e i flag Draft e Prerelease.
type Release struct {
	ID          int64
	Tag         string
	Name        string
	Target      string
	Author      string
	Draft       bool
	Prerelease  bool
	PublishedAt time.Time
	Assets      []*Asset
}

// Asset è un file allegato a una release del finto GitHub.
type Asset struct {
	ID        int64
	Name      string
	Data      []byte
	UpdatedAt time.Time
}

// Deployment è un deployment registrato dal finto GitHub, con gli stati che gli sono stati aggiunti in ordine di arrivo.
type Deployment struct {
	ID          int64
	SHA, Ref    string
	Environment string
	Payload     map[string]any
	CreatedAt   time.Time
	Statuses    []*DeploymentStatus
}

// DeploymentStatus è uno stato di un deployment (per esempio «success» o «failure»).
type DeploymentStatus struct {
	ID        int64
	State     string
	CreatedAt time.Time
}

// CheckRun è un controllo di un commit (stato e conclusione come li dà GitHub) registrato dal finto servizio per le prove.
type CheckRun struct {
	ID          int64
	Name        string
	Status      string
	Conclusion  string
	CompletedAt time.Time
}

// New crea un finto GitHub con una App (chiave RSA generata), un'installazione e un PAT.
func New() *Server {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return &Server{
		AppID: "4242", AppName: "Regia (finto)", InstallationID: "777", Key: key, TokenTTL: time.Hour,
		PATs: map[string]bool{}, PATLogins: map[string]string{},
		Permissions: map[string]string{"contents": "read", "metadata": "read", "deployments": "read", "checks": "read"},
		Limit:       5000, ResetEvery: time.Hour,
		Now:    time.Now,
		owners: map[string]string{}, repos: map[string]*Repo{}, tokens: map[string]time.Time{}, nextID: 1000,
		extra: map[string]*ExtraApp{}, codes: map[string]string{}, tokenPerms: map[string]map[string]string{},
	}
}

// PrivateKeyPEM è la chiave privata della App in PEM (come la scarica GitHub).
func (s *Server) PrivateKeyPEM() string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(s.Key)}))
}

func (s *Server) id() int64 { s.nextID++; return s.nextID }

// AddOwner aggiunge un'organizzazione (o un utente con kind "User").
func (s *Server) AddOwner(login, kind string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if kind == "" {
		kind = "Organization"
	}
	s.owners[login] = kind
}

// AddRepo aggiunge un repository con il branch predefinito main.
func (s *Server) AddRepo(owner, name string) *Repo {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.owners[owner]; !ok {
		s.owners[owner] = "Organization"
	}
	r := &Repo{ID: s.id(), Owner: owner, Name: name, DefaultBranch: "main", Checks: map[string][]*CheckRun{},
		Branches: map[string]string{"main": randSHA()}, Files: map[string]map[string][]byte{}, FileCommits: map[string]time.Time{}}
	s.repos[owner+"/"+name] = r
	return r
}

// RemoveRepo toglie un repository (per provare i repository scomparsi).
func (s *Server) RemoveRepo(full string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.repos, full)
}

// AddRelease pubblica una Release con gli allegati (nome → contenuto).
func (s *Server) AddRelease(full, tag, author string, at time.Time, assets map[string][]byte) *Release {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[full]
	rel := &Release{ID: s.id(), Tag: tag, Name: tag, Target: r.Branches[r.DefaultBranch], Author: author, PublishedAt: at.UTC()}
	names := make([]string, 0, len(assets))
	for n := range assets {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		rel.Assets = append(rel.Assets, &Asset{ID: s.id(), Name: n, Data: assets[n], UpdatedAt: at.UTC()})
	}
	r.Releases = append(r.Releases, rel)
	r.Tags = append([]*TagRef{{Name: tag, SHA: rel.Target}}, r.Tags...)
	return rel
}

// AddAsset aggiunge un allegato a una Release esistente (un finalize che completa il registro).
func (s *Server) AddAsset(full, tag, name string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rel := range s.repos[full].Releases {
		if rel.Tag == tag {
			rel.Assets = append(rel.Assets, &Asset{ID: s.id(), Name: name, Data: data, UpdatedAt: s.Now().UTC()})
		}
	}
}

// AddDeployment registra un deployment con il suo primo stato.
func (s *Server) AddDeployment(full, env, ref, sha string, payload map[string]any, state string, at time.Time) *Deployment {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[full]
	d := &Deployment{ID: s.id(), SHA: sha, Ref: ref, Environment: env, Payload: payload, CreatedAt: at.UTC()}
	if state != "" {
		d.Statuses = append(d.Statuses, &DeploymentStatus{ID: s.id(), State: state, CreatedAt: at.UTC()})
	}
	r.Deployments = append(r.Deployments, d)
	return d
}

// AddDeploymentStatus aggiunge uno stato a un deployment.
func (s *Server) AddDeploymentStatus(full string, id int64, state string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.repos[full].Deployments {
		if d.ID == id {
			d.Statuses = append(d.Statuses, &DeploymentStatus{ID: s.id(), State: state, CreatedAt: at.UTC()})
		}
	}
}

// Push sposta il branch su un nuovo commit e imposta i check run di quel commit.
func (s *Server) Push(full, branch string, checks []CheckRun) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[full]
	sha := randSHA()
	r.Branches[branch] = sha
	for _, c := range checks {
		c := c
		c.ID = s.id()
		r.Checks[sha] = append(r.Checks[sha], &c)
	}
	return sha
}

// SetCheck aggiorna (o aggiunge) un check run dell'ultimo commit di un branch.
func (s *Server) SetCheck(full, branch string, c CheckRun) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[full]
	sha := r.Branches[branch]
	for _, x := range r.Checks[sha] {
		if x.Name == c.Name {
			x.Status, x.Conclusion, x.CompletedAt = c.Status, c.Conclusion, c.CompletedAt
			return
		}
	}
	c.ID = s.id()
	r.Checks[sha] = append(r.Checks[sha], &c)
}

// SetFile scrive un file su un branch (nuovo commit); content nil cancella il file.
func (s *Server) SetFile(full, branch, file string, content []byte) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[full]
	if r.Files[branch] == nil {
		r.Files[branch] = map[string][]byte{}
	}
	if content == nil {
		delete(r.Files[branch], file)
	} else {
		r.Files[branch][file] = content
	}
	sha := randSHA()
	r.Branches[branch] = sha
	r.FileCommits[branch+"\x00"+file] = s.Now().UTC()
	return sha
}

// FailNext fa fallire la prossima richiesta il cui percorso inizia con prefix (dopo
// BasePath): status 429 o 403 con Retry-After (limite secondario), oppure 500.
func (s *Server) FailNext(prefix string, status, retryAfter int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNext = append(s.failNext, injected{prefix: prefix, status: status, retryAfter: retryAfter})
}

// SetRemaining imposta le richieste rimaste nella finestra corrente.
func (s *Server) SetRemaining(n int, resetIn time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.remaining = n
	s.resetAt = s.Now().Add(resetIn)
}

// IssuedTokens è il numero di token di installazione emessi.
func (s *Server) IssuedTokens() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.issued
}

// Requests restituisce le richieste ricevute ("GET /repos/…") e le azzera se reset.
func (s *Server) Requests(reset bool) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]string(nil), s.requests...)
	if reset {
		s.requests = nil
	}
	return out
}

// Count conta le richieste ricevute che contengono sub.
func (s *Server) Count(sub string) int {
	n := 0
	for _, r := range s.Requests(false) {
		if strings.Contains(r, sub) {
			n++
		}
	}
	return n
}

func randSHA() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// ---------------------------------------------------------------------
// HTTP
// ---------------------------------------------------------------------

// Handler restituisce il gestore HTTP del finto GitHub.
func (s *Server) Handler() http.Handler {
	b := s.BasePath
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+b+"/app/installations/{id}/access_tokens", s.accessToken)
	mux.HandleFunc("POST "+b+"/app-manifests/{code}/conversions", s.manifestConversion)
	mux.HandleFunc("POST "+b+"/repos/{owner}/{repo}/actions/workflows/{wf}/dispatches", s.authed(true, s.dispatch))
	mux.HandleFunc("GET "+b+"/app", s.appOnly(s.app))
	mux.HandleFunc("GET "+b+"/app/installations/{id}", s.appOnly(s.installation))
	mux.HandleFunc("GET "+b+"/rate_limit", s.authed(false, s.rateLimit))
	mux.HandleFunc("GET "+b+"/orgs/{owner}", s.authed(true, s.owner("Organization")))
	mux.HandleFunc("GET "+b+"/users/{owner}", s.authed(true, s.owner("User")))
	mux.HandleFunc("GET "+b+"/orgs/{owner}/repos", s.authed(true, s.ownerRepos("Organization")))
	mux.HandleFunc("GET "+b+"/users/{owner}/repos", s.authed(true, s.ownerRepos("User")))
	mux.HandleFunc("GET "+b+"/installation/repositories", s.authed(true, s.installationRepos))
	mux.HandleFunc("GET "+b+"/user", s.authed(true, s.user))
	mux.HandleFunc("GET "+b+"/user/repos", s.authed(true, s.userRepos))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}", s.authed(true, s.repo))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/tags", s.authed(true, s.tags))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/releases", s.authed(true, s.releases))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/releases/tags/{tag}", s.authed(true, s.releaseByTag))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/releases/assets/{id}", s.authed(true, s.asset))
	mux.HandleFunc("GET /_download/{id}", s.download)
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/deployments", s.authed(true, s.deployments))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/deployments/{id}/statuses", s.authed(true, s.deploymentStatuses))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/commits/{ref}/check-runs", s.authed(true, s.checkRuns))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/actions/workflows", s.authed(true, s.listWorkflows))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/commits", s.authed(true, s.commits))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/commits/{ref}", s.authed(true, s.commit))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/git/trees/{sha}", s.authed(true, s.sourceTree))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/branches/{branch}", s.authed(true, s.branch))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/contents/{path...}", s.authed(true, s.contents))
	// Scritture (pulls.go): adozione guidata di Regia.
	mux.HandleFunc("POST "+b+"/repos/{owner}/{repo}/git/refs", s.authed(true, s.createRef))
	mux.HandleFunc("PUT "+b+"/repos/{owner}/{repo}/contents/{path...}", s.authed(true, s.putContents))
	mux.HandleFunc("POST "+b+"/repos/{owner}/{repo}/pulls", s.authed(true, s.createPull))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/pulls/{n}", s.authed(true, s.getPull))
	mux.HandleFunc("GET "+b+"/repos/{owner}/{repo}/pulls", s.authed(true, s.listPulls))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		jsonError(w, http.StatusNotFound, "Not Found")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.Method+" "+strings.TrimPrefix(r.URL.Path, b))
		var inj *injected
		rel := strings.TrimPrefix(r.URL.Path, b)
		for i, f := range s.failNext {
			if strings.HasPrefix(rel, f.prefix) {
				inj = &f
				s.failNext = append(s.failNext[:i], s.failNext[i+1:]...)
				break
			}
		}
		s.mu.Unlock()
		if s.Enterprise != "" {
			w.Header().Set("X-GitHub-Enterprise-Version", s.Enterprise)
		}
		if inj != nil {
			if inj.retryAfter > 0 {
				w.Header().Set("Retry-After", strconv.Itoa(inj.retryAfter))
			}
			jsonError(w, inj.status, "You have exceeded a secondary rate limit. Please wait a few minutes before you try again.")
			return
		}
		mux.ServeHTTP(w, r)
	})
}
