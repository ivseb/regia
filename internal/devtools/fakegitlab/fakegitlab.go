//go:build devtools

// Package fakegitlab è un finto GitLab (API REST v4) per i test e per lo sviluppo
// (regia dev fake-gitlab). Copre solo le chiamate che usa il connettore di Regia:
// token (Bearer o PRIVATE-TOKEN) con scope e scadenza, gruppi e sottogruppi, progetti con
// paginazione offset e keyset (Link rel="next"), Release con link, pipeline, job e
// artefatti (archivio zip), Environments e Deployments, limiti di velocità (RateLimit-*,
// 429 con Retry-After) simulabili. I dati sono inventati.
package fakegitlab

import (
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

// Server è lo stato del finto GitLab.
type Server struct {
	mu sync.Mutex

	// BasePath è il prefisso dell'API (default /api/v4).
	BasePath string
	// Version è la versione dichiarata da /version.
	Version string
	// Tokens sono i token accettati, con le loro proprietà.
	Tokens map[string]*Token
	// NoTokenInfo spegne /personal_access_tokens/self (istanze precedenti alla 15.5).
	NoTokenInfo bool

	// Limiti di velocità: Limit richieste per finestra di ResetEvery (0 = nessuna intestazione).
	Limit      int
	ResetEvery time.Duration
	remaining  int
	resetAt    time.Time

	Now func() time.Time

	groups   map[string]bool
	projects []*Project
	nextID   int64
	requests []string
	failNext []injected
}

// Token è un token accettato.
type Token struct {
	Name      string
	Scopes    []string
	ExpiresAt string // AAAA-MM-GG
	Revoked   bool
}

type injected struct {
	prefix     string
	status     int
	retryAfter int
}

// Project è un progetto del finto GitLab.
type Project struct {
	ID            int64
	Full          string // gruppo/sottogruppo/nome
	Name          string
	DefaultBranch string
	Visibility    string
	Archived      bool
	Fork          bool
	Description   string
	Releases      []*Release // dalla più vecchia alla più recente
	Pipelines     []*Pipeline
	Deployments   []*Deployment
	Envs          []string
}

// Release è una Release.
type Release struct {
	Tag, Name, Author, Commit string
	At                        time.Time
	Upcoming                  bool
	Links                     []*Link
}

// Link è un link di una Release che punta a un file ospitato dal finto GitLab.
type Link struct {
	ID   int64
	Name string
	Data []byte
}

// Pipeline è una pipeline.
type Pipeline struct {
	ID      int64
	Ref     string
	SHA     string
	Status  string
	Created time.Time
	Updated time.Time
	Jobs    []*Job
}

// Job è un job; Artifacts sono i file dell'archivio (nome → contenuto).
type Job struct {
	ID           int64
	Name, Stage  string
	Status       string
	AllowFailure bool
	Finished     time.Time
	Artifacts    map[string][]byte
	// Expired: gli artefatti sono scaduti (il download risponde 404).
	Expired bool
}

// Deployment è un deployment.
type Deployment struct {
	ID      int64
	Env     string
	Ref     string
	SHA     string
	Status  string
	Tag     bool
	Created time.Time
	Updated time.Time
}

// New crea un finto GitLab senza dati.
func New() *Server {
	return &Server{
		BasePath: "/api/v4", Version: "17.5.1-ee", Tokens: map[string]*Token{}, Now: time.Now,
		groups: map[string]bool{}, nextID: 100,
	}
}

func (s *Server) id() int64 { s.nextID++; return s.nextID }

// AddToken registra un token accettato.
func (s *Server) AddToken(value, name string, scopes ...string) *Token {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := &Token{Name: name, Scopes: scopes}
	s.Tokens[value] = t
	return t
}

// AddGroup aggiunge un gruppo (anche un sottogruppo: acme/piattaforma).
func (s *Server) AddGroup(full string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.groups[full] = true
}

// AddProject aggiunge un progetto con il branch predefinito main.
func (s *Server) AddProject(full string) *Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := &Project{ID: s.id(), Full: full, Name: full[strings.LastIndex(full, "/")+1:], DefaultBranch: "main", Visibility: "private"}
	s.projects = append(s.projects, p)
	if i := strings.LastIndex(full, "/"); i > 0 {
		s.groups[full[:i]] = true
	}
	return p
}

// RemoveProject toglie un progetto (per provare i progetti scomparsi).
func (s *Server) RemoveProject(full string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, p := range s.projects {
		if p.Full == full {
			s.projects = append(s.projects[:i], s.projects[i+1:]...)
			return
		}
	}
}

func (s *Server) project(full string) *Project {
	for _, p := range s.projects {
		if p.Full == full {
			return p
		}
	}
	panic("fakegitlab: progetto inesistente " + full)
}

// ProjectID restituisce l'id numerico di un progetto.
func (s *Server) ProjectID(full string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.project(full).ID
}

// AddRelease pubblica una Release; links sono i file allegati come link (nome → contenuto).
func (s *Server) AddRelease(full, tag, author string, at time.Time, links map[string][]byte) *Release {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.project(full)
	rel := &Release{Tag: tag, Name: tag, Author: author, At: at.UTC(), Commit: randSHA(s.nextID)}
	names := make([]string, 0, len(links))
	for n := range links {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		rel.Links = append(rel.Links, &Link{ID: s.id(), Name: n, Data: links[n]})
	}
	p.Releases = append(p.Releases, rel)
	return rel
}

// AddLink aggiunge un link a una Release esistente (un allegato arrivato dopo).
func (s *Server) AddLink(full, tag, name string, data []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.project(full).Releases {
		if r.Tag == tag {
			r.Links = append(r.Links, &Link{ID: s.id(), Name: name, Data: data})
		}
	}
}

// JobSpec descrive un job di una pipeline.
type JobSpec struct {
	Name, Stage  string
	Status       string
	AllowFailure bool
	Artifacts    map[string][]byte
}

// AddPipeline aggiunge una pipeline su un ref (branch o tag) e ne restituisce l'id.
func (s *Server) AddPipeline(full, ref, status string, at time.Time, jobs ...JobSpec) *Pipeline {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.project(full)
	pl := &Pipeline{ID: s.id(), Ref: ref, SHA: randSHA(s.nextID), Status: status, Created: at.UTC(), Updated: at.UTC()}
	for _, j := range jobs {
		st := j.Stage
		if st == "" {
			st = "test"
		}
		pl.Jobs = append(pl.Jobs, &Job{ID: s.id(), Name: j.Name, Stage: st, Status: j.Status, AllowFailure: j.AllowFailure,
			Finished: at.UTC(), Artifacts: j.Artifacts})
	}
	p.Pipelines = append(p.Pipelines, pl)
	return pl
}

// SetPipelineStatus cambia lo stato di una pipeline (e dei job ancora aperti, se conclusa).
func (s *Server) SetPipelineStatus(full string, id int64, status string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, pl := range s.project(full).Pipelines {
		if pl.ID == id {
			pl.Status, pl.Updated = status, at.UTC()
			for _, j := range pl.Jobs {
				if j.Status == "running" || j.Status == "pending" {
					j.Status = status
					j.Finished = at.UTC()
				}
			}
		}
	}
}

// AddEnvironment registra un ambiente senza deployment.
func (s *Server) AddEnvironment(full, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.project(full)
	for _, e := range p.Envs {
		if e == name {
			return
		}
	}
	p.Envs = append(p.Envs, name)
}

// AddDeployment registra un deployment (e l'ambiente).
func (s *Server) AddDeployment(full, env, ref, sha string, tag bool, status string, at time.Time) *Deployment {
	s.mu.Lock()
	defer s.mu.Unlock()
	p := s.project(full)
	d := &Deployment{ID: s.id(), Env: env, Ref: ref, SHA: sha, Tag: tag, Status: status, Created: at.UTC(), Updated: at.UTC()}
	p.Deployments = append(p.Deployments, d)
	found := false
	for _, e := range p.Envs {
		found = found || e == env
	}
	if !found {
		p.Envs = append(p.Envs, env)
	}
	return d
}

// SetDeploymentStatus cambia lo stato di un deployment.
func (s *Server) SetDeploymentStatus(full string, id int64, status string, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.project(full).Deployments {
		if d.ID == id {
			d.Status, d.Updated = status, at.UTC()
		}
	}
}

// FailNext fa rispondere con uno stato di errore alle prossime richieste il cui percorso
// inizia con prefix (dopo il prefisso dell'API).
func (s *Server) FailNext(prefix string, status, retryAfter int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.failNext = append(s.failNext, injected{prefix, status, retryAfter})
}

// SetRemaining simula una finestra di limiti quasi esaurita.
func (s *Server) SetRemaining(n int, resetIn time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Limit == 0 {
		s.Limit = 2000
	}
	s.remaining, s.resetAt = n, s.Now().Add(resetIn)
}

// Requests restituisce (e, con reset, svuota) l'elenco delle richieste ricevute.
func (s *Server) Requests(reset bool) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := append([]string(nil), s.requests...)
	if reset {
		s.requests = nil
	}
	return out
}

// Count conta le richieste ricevute il cui percorso contiene sub.
func (s *Server) Count(sub string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, r := range s.requests {
		if strings.Contains(r, sub) {
			n++
		}
	}
	return n
}

func randSHA(seed int64) string {
	const hex = "0123456789abcdef"
	b := make([]byte, 40)
	x := uint64(seed)*6364136223846793005 + 1442695040888963407
	for i := range b {
		x = x*6364136223846793005 + 1442695040888963407
		b[i] = hex[(x>>33)&15]
	}
	return string(b)
}

// ---------------------------------------------------------------------
// HTTP
// ---------------------------------------------------------------------

// Handler è l'handler HTTP dell'API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	b := s.BasePath
	mux.HandleFunc("GET "+b+"/version", s.authed(s.version))
	mux.HandleFunc("GET "+b+"/personal_access_tokens/self", s.authed(s.tokenSelf))
	mux.HandleFunc("GET "+b+"/groups/{id}", s.authed(s.group))
	mux.HandleFunc("GET "+b+"/groups/{id}/projects", s.authed(s.groupProjects))
	mux.HandleFunc("GET "+b+"/projects/{id}", s.authed(s.projectGet))
	mux.HandleFunc("GET "+b+"/projects/{id}/releases", s.authed(s.releases))
	mux.HandleFunc("GET "+b+"/projects/{id}/releases/{tag}", s.authed(s.releaseByTag))
	mux.HandleFunc("GET "+b+"/projects/{id}/pipelines", s.authed(s.pipelines))
	mux.HandleFunc("GET "+b+"/projects/{id}/pipelines/{pid}/jobs", s.authed(s.jobs))
	mux.HandleFunc("GET "+b+"/projects/{id}/jobs/{jid}/artifacts", s.authed(s.artifacts))
	mux.HandleFunc("GET "+b+"/projects/{id}/deployments", s.authed(s.deployments))
	mux.HandleFunc("GET "+b+"/projects/{id}/environments", s.authed(s.environments))
	mux.HandleFunc("GET "+b+"/projects/{id}/links/{lid}/download", s.authed(s.linkDownload))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mux.ServeHTTP(w, r)
	})
}
