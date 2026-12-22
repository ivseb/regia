//go:build devtools

package fakegitlab

import (
	"archive/zip"
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

func (s *Server) projectJSON(p *Project, host string) map[string]any {
	var forked any
	if p.Fork {
		forked = map[string]any{"id": 1}
	}
	return map[string]any{"id": p.ID, "name": p.Name, "path": p.Name, "path_with_namespace": p.Full, "default_branch": p.DefaultBranch,
		"web_url": host + "/" + p.Full, "description": p.Description, "archived": p.Archived, "visibility": p.Visibility, "forked_from_project": forked}
}

// page legge page e per_page.
func page(r *http.Request) (n, per int) {
	n, _ = strconv.Atoi(r.URL.Query().Get("page"))
	per, _ = strconv.Atoi(r.URL.Query().Get("per_page"))
	if n < 1 {
		n = 1
	}
	if per < 1 || per > 100 {
		per = 20
	}
	return
}

// paginate scrive una pagina (offset) con l'intestazione Link.
func paginate[T any](w http.ResponseWriter, r *http.Request, items []T) {
	n, per := page(r)
	lo, hi := (n-1)*per, n*per
	if lo > len(items) {
		lo = len(items)
	}
	if hi > len(items) {
		hi = len(items)
	}
	if hi < len(items) {
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(n+1))
		q.Set("per_page", strconv.Itoa(per))
		w.Header().Set("Link", fmt.Sprintf(`<%s%s?%s>; rel="next"`, origin(r), r.URL.Path, q.Encode()))
	}
	if lo == hi {
		writeJSON(w, []T{})
		return
	}
	writeJSON(w, items[lo:hi])
}

func (s *Server) groupProjects(w http.ResponseWriter, r *http.Request) {
	full := r.PathValue("id")
	if !s.groups[full] {
		jsonError(w, http.StatusNotFound, "404 Group Not Found")
		return
	}
	var list []*Project
	for _, p := range s.projects {
		if strings.HasPrefix(p.Full, full+"/") && (r.URL.Query().Get("include_subgroups") == "true" || !strings.Contains(strings.TrimPrefix(p.Full, full+"/"), "/")) {
			list = append(list, p)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].ID < list[j].ID })
	host := origin(r)
	if r.URL.Query().Get("pagination") == "keyset" {
		// Keyset: id_after, l'ordine è per id; il Link porta il cursore.
		after, _ := strconv.ParseInt(r.URL.Query().Get("id_after"), 10, 64)
		_, per := page(r)
		var out []map[string]any
		var last int64
		more := false
		for _, p := range list {
			if p.ID <= after {
				continue
			}
			if len(out) == per {
				more = true
				break
			}
			out = append(out, s.projectJSON(p, host))
			last = p.ID
		}
		if more {
			q := r.URL.Query()
			q.Set("id_after", strconv.FormatInt(last, 10))
			q.Set("per_page", strconv.Itoa(per))
			w.Header().Set("Link", fmt.Sprintf(`<%s%s?%s>; rel="next"`, host, r.URL.Path, q.Encode()))
		}
		if out == nil {
			out = []map[string]any{}
		}
		writeJSON(w, out)
		return
	}
	var out []map[string]any
	for _, p := range list {
		out = append(out, s.projectJSON(p, host))
	}
	paginate(w, r, out)
}

func (s *Server) find(w http.ResponseWriter, r *http.Request) *Project {
	raw := r.PathValue("id")
	id, _ := strconv.ParseInt(raw, 10, 64)
	for _, p := range s.projects {
		if p.ID == id || p.Full == raw {
			return p
		}
	}
	jsonError(w, http.StatusNotFound, "404 Project Not Found")
	return nil
}

func (s *Server) projectGet(w http.ResponseWriter, r *http.Request) {
	if p := s.find(w, r); p != nil {
		writeJSON(w, s.projectJSON(p, origin(r)))
	}
}

func (s *Server) releaseJSON(p *Project, rel *Release, host string) map[string]any {
	links := []map[string]any{}
	for _, l := range rel.Links {
		u := fmt.Sprintf("%s%s/projects/%d/links/%d/download", host, s.BasePath, p.ID, l.ID)
		links = append(links, map[string]any{"id": l.ID, "name": l.Name, "url": u, "direct_asset_url": u, "link_type": "other"})
	}
	return map[string]any{"tag_name": rel.Tag, "name": rel.Name, "description": "", "created_at": rel.At.Format(time.RFC3339), "released_at": rel.At.Format(time.RFC3339),
		"upcoming_release": rel.Upcoming, "author": map[string]any{"username": rel.Author}, "commit": map[string]any{"id": rel.Commit},
		"assets": map[string]any{"count": len(links), "sources": []any{}, "links": links},
		"_links": map[string]any{"self": host + "/" + p.Full + "/-/releases/" + rel.Tag}}
}

func (s *Server) releases(w http.ResponseWriter, r *http.Request) {
	p := s.find(w, r)
	if p == nil {
		return
	}
	var out []map[string]any
	for i := len(p.Releases) - 1; i >= 0; i-- {
		out = append(out, s.releaseJSON(p, p.Releases[i], origin(r)))
	}
	paginate(w, r, out)
}

func (s *Server) releaseByTag(w http.ResponseWriter, r *http.Request) {
	p := s.find(w, r)
	if p == nil {
		return
	}
	for _, rel := range p.Releases {
		if rel.Tag == r.PathValue("tag") {
			writeJSON(w, s.releaseJSON(p, rel, origin(r)))
			return
		}
	}
	jsonError(w, http.StatusNotFound, "404 Not Found")
}

func (s *Server) linkDownload(w http.ResponseWriter, r *http.Request) {
	p := s.find(w, r)
	if p == nil {
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("lid"), 10, 64)
	for _, rel := range p.Releases {
		for _, l := range rel.Links {
			if l.ID == id {
				w.Header().Set("Content-Type", "application/octet-stream")
				_, _ = w.Write(l.Data)
				return
			}
		}
	}
	jsonError(w, http.StatusNotFound, "404 Not Found")
}

func (s *Server) pipelines(w http.ResponseWriter, r *http.Request) {
	p := s.find(w, r)
	if p == nil {
		return
	}
	ref := r.URL.Query().Get("ref")
	var out []map[string]any
	for i := len(p.Pipelines) - 1; i >= 0; i-- {
		pl := p.Pipelines[i]
		if ref != "" && pl.Ref != ref {
			continue
		}
		out = append(out, map[string]any{"id": pl.ID, "sha": pl.SHA, "ref": pl.Ref, "status": pl.Status, "created_at": pl.Created.Format(time.RFC3339),
			"updated_at": pl.Updated.Format(time.RFC3339), "web_url": fmt.Sprintf("%s/%s/-/pipelines/%d", origin(r), p.Full, pl.ID)})
	}
	paginate(w, r, out)
}

func (s *Server) jobs(w http.ResponseWriter, r *http.Request) {
	p := s.find(w, r)
	if p == nil {
		return
	}
	pid, _ := strconv.ParseInt(r.PathValue("pid"), 10, 64)
	for _, pl := range p.Pipelines {
		if pl.ID != pid {
			continue
		}
		var out []map[string]any
		for _, j := range pl.Jobs {
			m := map[string]any{"id": j.ID, "name": j.Name, "stage": j.Stage, "status": j.Status, "allow_failure": j.AllowFailure,
				"web_url": fmt.Sprintf("%s/%s/-/jobs/%d", origin(r), p.Full, j.ID), "finished_at": j.Finished.Format(time.RFC3339)}
			if len(j.Artifacts) > 0 {
				m["artifacts_file"] = map[string]any{"filename": "artifacts.zip", "size": len(zipOf(j.Artifacts))}
			}
			out = append(out, m)
		}
		paginate(w, r, out)
		return
	}
	jsonError(w, http.StatusNotFound, "404 Not Found")
}

func zipOf(files map[string][]byte) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f, _ := zw.Create("report/" + n)
		_, _ = f.Write(files[n])
	}
	_ = zw.Close()
	return buf.Bytes()
}

func (s *Server) artifacts(w http.ResponseWriter, r *http.Request) {
	p := s.find(w, r)
	if p == nil {
		return
	}
	jid, _ := strconv.ParseInt(r.PathValue("jid"), 10, 64)
	for _, pl := range p.Pipelines {
		for _, j := range pl.Jobs {
			if j.ID == jid && len(j.Artifacts) > 0 && !j.Expired {
				w.Header().Set("Content-Type", "application/zip")
				_, _ = w.Write(zipOf(j.Artifacts))
				return
			}
		}
	}
	jsonError(w, http.StatusNotFound, "404 Not Found")
}

func (s *Server) deployments(w http.ResponseWriter, r *http.Request) {
	p := s.find(w, r)
	if p == nil {
		return
	}
	env := r.URL.Query().Get("environment")
	list := append([]*Deployment(nil), p.Deployments...)
	sort.SliceStable(list, func(i, j int) bool { return list[i].Updated.After(list[j].Updated) })
	var out []map[string]any
	for _, d := range list {
		if env != "" && d.Env != env {
			continue
		}
		out = append(out, map[string]any{"id": d.ID, "iid": d.ID, "ref": d.Ref, "sha": d.SHA, "status": d.Status,
			"created_at": d.Created.Format(time.RFC3339), "updated_at": d.Updated.Format(time.RFC3339),
			"environment": map[string]any{"id": 1, "name": d.Env}, "deployable": map[string]any{"tag": d.Tag}})
	}
	paginate(w, r, out)
}

func (s *Server) environments(w http.ResponseWriter, r *http.Request) {
	p := s.find(w, r)
	if p == nil {
		return
	}
	var out []map[string]any
	for i, e := range p.Envs {
		tier := "other"
		if e == "production" || e == "prod" {
			tier = "production"
		}
		out = append(out, map[string]any{"id": i + 1, "name": e, "tier": tier, "state": "available"})
	}
	paginate(w, r, out)
}

// Escape serve ai test per costruire percorsi di gruppo.
func Escape(s string) string { return url.PathEscape(s) }
