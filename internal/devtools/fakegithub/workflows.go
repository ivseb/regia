//go:build devtools

package fakegithub

import (
	"net/http"
	"time"
)

// Workflow di GitHub Actions del finto GitHub: l'elenco (GET /repos/{r}/actions/workflows, come
// GitHub: serve il permesso «Actions» in lettura) e il file YAML nel ramo predefinito (letto con
// la contents API come ogni altro file).

// Workflow è una pipeline di un repository.
type Workflow struct {
	ID        int64
	Name      string
	Path      string
	State     string
	UpdatedAt time.Time
}

// AddWorkflow aggiunge un workflow all'elenco del repository e ne scrive il file YAML nel ramo
// predefinito (path vuoto: nessun file, come i workflow dinamici di GitHub). Restituisce l'id.
func (s *Server) AddWorkflow(full, name, path string, yaml string) int64 {
	s.mu.Lock()
	r := s.repos[full]
	branch := r.DefaultBranch
	w := &Workflow{ID: s.id(), Name: name, Path: path, State: "active", UpdatedAt: s.Now().UTC()}
	r.Workflows = append(r.Workflows, w)
	s.mu.Unlock()
	if path != "" && yaml != "" {
		s.SetFile(full, branch, path, []byte(yaml))
	}
	return w.ID
}

func (s *Server) listWorkflows(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.NoActions {
		jsonError(w, http.StatusForbidden, "Resource not accessible by integration")
		return
	}
	out := []map[string]any{}
	for _, x := range rp.Workflows {
		out = append(out, map[string]any{"id": x.ID, "name": x.Name, "path": x.Path, "state": x.State, "updated_at": x.UpdatedAt.Format(time.RFC3339),
			"html_url": "https://github.example.test/" + rp.Owner + "/" + rp.Name + "/actions/workflows/" + x.Path})
	}
	writeJSON(w, map[string]any{"total_count": len(out), "workflows": out})
}
