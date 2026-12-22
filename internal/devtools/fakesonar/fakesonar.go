//go:build devtools

// Package fakesonar è un finto SonarQube (Server o Cloud) in memoria, con dati inventati, per
// provare il connettore DevSecOps senza un server vero (regia dev fake-sonar) e per i test.
//
// Copre il poco che il connettore usa, sotto /api:
//   - authentication/validate, server/version;
//   - components/search?qualifiers=TRK (paginato con p e ps; con Organization impostata
//     l'organizzazione è obbligatoria, come su SonarQube Cloud), components/show;
//   - project_branches/list, qualitygates/project_status, measures/component (anche per ramo).
//
// Il token entra come «Authorization: Bearer»; BasicOnly simula SonarQube 9.x, che lo accetta
// solo come utente di Basic. I progetti negati rispondono 403, quelli sconosciuti 404. Solo GET:
// come il connettore, legge soltanto.
package fakesonar

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Layout è il formato delle date della Web API.
const Layout = "2006-01-02T15:04:05-0700"

// Condition è una condizione del quality gate.
type Condition struct {
	Metric, Status, Comparator, Threshold, Actual string
}

// Branch è un ramo analizzato.
type Branch struct {
	Name       string
	Main       bool
	Analysis   time.Time
	Gate       string // OK | ERROR | NONE
	Conditions []Condition
	Measures   map[string]string
}

// Project è un progetto.
type Project struct {
	Key, Name string
	Branches  []*Branch // il primo con Main è il principale
}

// Server è il finto Sonar.
type Server struct {
	mu       sync.Mutex
	tokens   map[string]bool
	projects []*Project
	denied   map[string]bool
	// Organization: se non vuota, components/search la vuole (SonarQube Cloud).
	Organization string
	// BasicOnly: il token entra solo come utente di Basic (SonarQube 9.x).
	BasicOnly bool
	// Version è la risposta di api/server/version.
	Version  string
	Requests int
	// Paths sono i percorsi chiamati (per i test).
	Paths []string
}

// New crea un server vuoto.
func New() *Server {
	return &Server{tokens: map[string]bool{}, denied: map[string]bool{}, Version: "10.7.0.96327"}
}

// AddToken accetta un token.
func (s *Server) AddToken(t string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[t] = true
}

// Add aggiunge (o sostituisce) un progetto.
func (s *Server) Add(p *Project) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.projects = slices.DeleteFunc(s.projects, func(x *Project) bool { return x.Key == p.Key })
	s.projects = append(s.projects, p)
}

// Deny nega la lettura di un progetto (403).
func (s *Server) Deny(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.denied[key] = true
}

// Project restituisce un progetto (per cambiarlo nei test).
func (s *Server) Project(key string) *Project {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.projects {
		if p.Key == key {
			return p
		}
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"errors": []map[string]string{{"msg": msg}}})
}

func (s *Server) authorized(r *http.Request) bool {
	if s.BasicOnly {
		u, _, ok := r.BasicAuth()
		return ok && s.tokens[u]
	}
	h := r.Header.Get("Authorization")
	return strings.HasPrefix(h, "Bearer ") && s.tokens[strings.TrimPrefix(h, "Bearer ")]
}

// Handler è il gestore HTTP.
func (s *Server) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.Requests++
		s.Paths = append(s.Paths, r.URL.Path)
		if r.Method != http.MethodGet {
			fail(w, http.StatusMethodNotAllowed, "solo lettura")
			return
		}
		q := r.URL.Query()
		if r.URL.Path == "/api/authentication/validate" {
			writeJSON(w, http.StatusOK, map[string]bool{"valid": s.authorized(r)})
			return
		}
		if !s.authorized(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/server/version":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(s.Version))
		case "/api/components/search":
			s.search(w, q)
		case "/api/components/show":
			s.showComponent(w, q)
		case "/api/project_branches/list":
			s.listBranches(w, q)
		case "/api/qualitygates/project_status":
			s.projectStatus(w, q)
		case "/api/measures/component":
			s.componentMeasures(w, q)
		default:
			fail(w, http.StatusNotFound, "Unknown url : "+r.URL.Path)
		}
	})
}

// showComponent risponde a components/show con chiave, nome e data dell'ultima analisi del ramo principale.
func (s *Server) showComponent(w http.ResponseWriter, q url.Values) {
	p, ok := s.project(w, q.Get("component"))
	if !ok {
		return
	}
	c := map[string]any{"key": p.Key, "name": p.Name, "qualifier": "TRK"}
	if b := mainBranch(p); b != nil && !b.Analysis.IsZero() {
		c["analysisDate"] = b.Analysis.Format(Layout)
	}
	writeJSON(w, http.StatusOK, map[string]any{"component": c})
}

// listBranches risponde a project_branches/list con i rami del progetto e il loro quality gate.
func (s *Server) listBranches(w http.ResponseWriter, q url.Values) {
	p, ok := s.project(w, q.Get("project"))
	if !ok {
		return
	}
	out := []map[string]any{}
	for _, b := range p.Branches {
		x := map[string]any{"name": b.Name, "isMain": b.Main, "type": "BRANCH", "status": map[string]string{"qualityGateStatus": b.Gate}}
		if !b.Analysis.IsZero() {
			x["analysisDate"] = b.Analysis.Format(Layout)
		}
		out = append(out, x)
	}
	writeJSON(w, http.StatusOK, map[string]any{"branches": out})
}

// projectStatus risponde a qualitygates/project_status con lo stato e le condizioni del ramo.
func (s *Server) projectStatus(w http.ResponseWriter, q url.Values) {
	p, ok := s.project(w, q.Get("projectKey"))
	if !ok {
		return
	}
	b, ok := branch(w, p, q.Get("branch"))
	if !ok {
		return
	}
	conds := []map[string]string{}
	for _, c := range b.Conditions {
		conds = append(conds, map[string]string{"status": c.Status, "metricKey": c.Metric, "comparator": c.Comparator,
			"errorThreshold": c.Threshold, "actualValue": c.Actual})
	}
	gate := b.Gate
	if gate == "" {
		gate = "NONE"
	}
	writeJSON(w, http.StatusOK, map[string]any{"projectStatus": map[string]any{"status": gate, "conditions": conds, "ignoredConditions": false}})
}

// componentMeasures risponde a measures/component con le sole metriche chieste che il ramo ha.
func (s *Server) componentMeasures(w http.ResponseWriter, q url.Values) {
	p, ok := s.project(w, q.Get("component"))
	if !ok {
		return
	}
	b, ok := branch(w, p, q.Get("branch"))
	if !ok {
		return
	}
	want := strings.Split(q.Get("metricKeys"), ",")
	ms := []map[string]string{}
	for _, k := range want {
		if v, ok := b.Measures[k]; ok {
			ms = append(ms, map[string]string{"metric": k, "value": v})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"component": map[string]any{"key": p.Key, "name": p.Name, "qualifier": "TRK", "measures": ms}})
}

func (s *Server) search(w http.ResponseWriter, q map[string][]string) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	if get("qualifiers") != "TRK" {
		fail(w, http.StatusBadRequest, "The 'qualifiers' parameter is missing")
		return
	}
	if s.Organization != "" && get("organization") != s.Organization {
		fail(w, http.StatusNotFound, "No organization for key '"+get("organization")+"'")
		return
	}
	page, _ := strconv.Atoi(get("p"))
	size, _ := strconv.Atoi(get("ps"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 500 {
		size = 100
	}
	list := slices.Clone(s.projects)
	slices.SortFunc(list, func(a, b *Project) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	out := []map[string]string{}
	for i := (page - 1) * size; i < len(list) && i < page*size; i++ {
		out = append(out, map[string]string{"key": list[i].Key, "name": list[i].Name, "qualifier": "TRK", "project": list[i].Key})
	}
	writeJSON(w, http.StatusOK, map[string]any{"paging": map[string]int{"pageIndex": page, "pageSize": size, "total": len(list)}, "components": out})
}

func (s *Server) project(w http.ResponseWriter, key string) (*Project, bool) {
	if s.denied[key] {
		fail(w, http.StatusForbidden, "Insufficient privileges")
		return nil, false
	}
	for _, p := range s.projects {
		if p.Key == key {
			return p, true
		}
	}
	fail(w, http.StatusNotFound, "Project '"+key+"' not found")
	return nil, false
}

func mainBranch(p *Project) *Branch {
	for _, b := range p.Branches {
		if b.Main {
			return b
		}
	}
	return nil
}

func branch(w http.ResponseWriter, p *Project, name string) (*Branch, bool) {
	if name == "" {
		if b := mainBranch(p); b != nil {
			return b, true
		}
		return &Branch{Name: "main", Main: true, Gate: "NONE", Measures: map[string]string{}}, true
	}
	for _, b := range p.Branches {
		if b.Name == name {
			return b, true
		}
	}
	fail(w, http.StatusNotFound, "Branch '"+name+"' in project '"+p.Key+"' not found")
	return nil, false
}

// ---------------------------------------------------------------------
// Dati inventati
// ---------------------------------------------------------------------

func measures(bugs, vulns, hotspots, smells int, coverage, dup string, rel, sec, maint, review int, ncloc int) map[string]string {
	r := func(n int) string { return strconv.Itoa(n) + ".0" }
	return map[string]string{
		"bugs": strconv.Itoa(bugs), "vulnerabilities": strconv.Itoa(vulns), "security_hotspots": strconv.Itoa(hotspots),
		"code_smells": strconv.Itoa(smells), "coverage": coverage, "duplicated_lines_density": dup,
		"reliability_rating": r(rel), "security_rating": r(sec), "sqale_rating": r(maint), "security_review_rating": r(review),
		"ncloc": strconv.Itoa(ncloc),
	}
}

// Demo carica tre progetti inventati: «Catalogo prodotti» con il quality gate superato,
// «Ordini web» con il gate fallito sulla copertura del codice nuovo e un ramo di rilascio, e
// «Strumenti interni» mai analizzato.
func Demo(s *Server, now time.Time) {
	s.Add(&Project{Key: "acme_catalogo-prodotti", Name: "Catalogo prodotti", Branches: []*Branch{
		{Name: "main", Main: true, Analysis: now.Add(-3 * time.Hour), Gate: "OK",
			Conditions: []Condition{{"new_coverage", "OK", "LT", "80", "86.4"}, {"new_duplicated_lines_density", "OK", "GT", "3", "0.8"}, {"new_violations", "OK", "GT", "0", "0"}},
			Measures:   measures(0, 0, 1, 42, "84.2", "1.9", 1, 1, 1, 2, 18240)},
	}})
	s.Add(&Project{Key: "acme_ordini-web", Name: "Ordini web", Branches: []*Branch{
		{Name: "main", Main: true, Analysis: now.Add(-26 * time.Hour), Gate: "ERROR",
			Conditions: []Condition{{"new_coverage", "ERROR", "LT", "80", "62.5"}, {"new_duplicated_lines_density", "OK", "GT", "3", "1.2"}, {"new_security_hotspots_reviewed", "ERROR", "LT", "100", "50.0"}},
			Measures:   measures(3, 1, 4, 187, "58.7", "4.3", 3, 2, 1, 4, 32110)},
		{Name: "release/2.4", Analysis: now.Add(-9 * 24 * time.Hour), Gate: "OK",
			Conditions: []Condition{{"new_coverage", "OK", "LT", "80", "81.0"}},
			Measures:   measures(1, 0, 0, 160, "61.0", "4.0", 2, 1, 1, 1, 31800)},
	}})
	s.Add(&Project{Key: "acme_strumenti-interni", Name: "Strumenti interni"})
}

// DemoRegia carica progetti allineati al tenant «demo» di Regia: le chiavi sono i nomi dei
// servizi dei dati demo DevSecOps (pagamenti-gateway, clienti-api…), così le proposte di
// associazione arrivano dal servizio. Il gateway dei pagamenti ha il quality gate fallito,
// l'ETL del data warehouse non è analizzato da quaranta giorni.
// Lo usa `regia dev fake-sonar --regia-demo`.
func DemoRegia(s *Server, now time.Time) {
	day := 24 * time.Hour
	ok := func(cov string) []Condition {
		return []Condition{{"new_coverage", "OK", "LT", "80", cov}, {"new_duplicated_lines_density", "OK", "GT", "3", "0.9"}, {"new_violations", "OK", "GT", "0", "0"}}
	}
	add := func(key, name string, ago time.Duration, gate string, conds []Condition, m map[string]string) {
		s.Add(&Project{Key: key, Name: name, Branches: []*Branch{{Name: "main", Main: true, Analysis: now.Add(-ago), Gate: gate, Conditions: conds, Measures: m}}})
	}
	add("pagamenti-gateway", "Pagamenti gateway", 5*time.Hour, "ERROR",
		[]Condition{{"new_coverage", "ERROR", "LT", "80", "64.1"}, {"new_vulnerabilities", "ERROR", "GT", "0", "1"}, {"new_duplicated_lines_density", "OK", "GT", "3", "1.4"}},
		measures(2, 1, 3, 96, "71.3", "2.8", 3, 4, 1, 4, 21450))
	add("clienti-api", "Clienti API", 20*time.Hour, "OK", ok("88.0"), measures(0, 0, 0, 58, "82.6", "1.1", 1, 1, 1, 1, 27800))
	add("clienti-worker", "Clienti worker", 2*day, "OK", ok("91.2"), measures(0, 0, 0, 12, "79.4", "0.4", 1, 1, 1, 1, 6200))
	add("area-clienti-web", "Area clienti web", 3*time.Hour, "OK", ok("83.5"), measures(1, 0, 2, 140, "74.0", "3.2", 2, 1, 1, 3, 15600))
	add("app-mobile-bff", "App mobile BFF", 30*time.Hour, "OK", ok("85.0"), measures(0, 0, 1, 33, "80.1", "0.7", 1, 1, 1, 2, 8900))
	add("dwh-etl", "DWH ETL", 40*day, "OK", ok("80.5"), measures(0, 0, 0, 210, "45.0", "6.1", 1, 1, 2, 1, 12400))
}
