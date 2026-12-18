//go:build devtools

package fakegithub

import (
	"net/http"
	"time"
)

// Commit con messaggio e file cambiati del finto GitHub, per la lettura dei commit legati agli
// elementi (docs/development/element-commits.md): l'elenco del branch predefinito
// (GET /repos/{r}/commits senza path) e il singolo commit con i file
// (GET /repos/{r}/commits/{sha}), come su GitHub. Mai il contenuto: niente patch.

// Commit è un commit del branch predefinito.
type Commit struct {
	SHA     string
	Message string
	Author  string
	At      time.Time
	Files   []File
}

// File è un file cambiato da un commit.
type File struct {
	Path      string
	Status    string // added | modified | removed | renamed
	Additions int
	Deletions int
}

// AddCommit aggiunge un commit all'elenco del branch predefinito e ne restituisce lo sha. La punta
// del branch non cambia: i controlli e i file restano dove sono.
func (s *Server) AddCommit(full, message, author string, at time.Time, files ...File) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[full]
	sha := randSHA()
	r.Commits = append([]*Commit{{SHA: sha, Message: message, Author: author, At: at.UTC(), Files: files}}, r.Commits...)
	return sha
}

func (r *Repo) commitJSON(c *Commit) map[string]any {
	d := c.At.Format(time.RFC3339)
	return map[string]any{"sha": c.SHA, "html_url": "https://github.example.test/" + r.Owner + "/" + r.Name + "/commit/" + c.SHA,
		"commit": map[string]any{"message": c.Message, "author": map[string]any{"name": c.Author, "email": "dev@example.test", "date": d},
			"committer": map[string]any{"date": d}}}
}

// listCommits: i commit del branch predefinito dalla data since (RFC 3339) in poi.
func (r *Repo) listCommits(since string) []map[string]any {
	from, _ := time.Parse(time.RFC3339, since)
	out := []map[string]any{}
	for _, c := range r.Commits {
		if !c.At.Before(from) {
			out = append(out, r.commitJSON(c))
		}
	}
	return out
}

// commit: GET /repos/{r}/commits/{sha}, con i file cambiati.
func (s *Server) commit(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range rp.Commits {
		if c.SHA != r.PathValue("ref") {
			continue
		}
		out := rp.commitJSON(c)
		files := []map[string]any{}
		for _, f := range c.Files {
			files = append(files, map[string]any{"filename": f.Path, "status": f.Status, "additions": f.Additions, "deletions": f.Deletions,
				"changes": f.Additions + f.Deletions})
		}
		out["files"] = files
		writeJSON(w, out)
		return
	}
	jsonError(w, http.StatusUnprocessableEntity, "No commit found for SHA: "+r.PathValue("ref"))
}

// AddTag mette un tag senza Release su un commit del repository (aggiunto con AddCommit).
func (s *Server) AddTag(full, tag, sha string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.repos[full]
	r.Tags = append([]*TagRef{{Name: tag, SHA: sha}}, r.Tags...)
}

// tags: GET /repos/{r}/tags, dal più recente.
func (s *Server) tags(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []map[string]any{}
	for _, t := range rp.Tags {
		out = append(out, map[string]any{"name": t.Name, "commit": map[string]any{"sha": t.SHA}})
	}
	writeJSON(w, out)
}
