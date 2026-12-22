//go:build devtools

package fakegithub

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"path"
	"sort"
	"strconv"
	"strings"
)

// paginate scrive una pagina dell'elenco con l'intestazione Link.
func paginate[T any](w http.ResponseWriter, r *http.Request, items []T) {
	per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if per <= 0 {
		per = 30
	}
	if per > 100 {
		per = 100
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page <= 0 {
		page = 1
	}
	start := (page - 1) * per
	if start > len(items) {
		start = len(items)
	}
	end := min(start+per, len(items))
	if end < len(items) {
		q := r.URL.Query()
		q.Set("page", strconv.Itoa(page+1))
		q.Set("per_page", strconv.Itoa(per))
		next := origin(r) + r.URL.Path + "?" + q.Encode()
		q.Set("page", strconv.Itoa((len(items)+per-1)/per))
		last := origin(r) + r.URL.Path + "?" + q.Encode()
		w.Header().Set("Link", fmt.Sprintf(`<%s>; rel="next", <%s>; rel="last"`, next, last))
	}
	out := items[start:end]
	if out == nil {
		out = []T{}
	}
	writeJSON(w, out)
}

func (s *Server) repoJSON(r *Repo, host string) map[string]any {
	full := r.Owner + "/" + r.Name
	return map[string]any{"id": r.ID, "name": r.Name, "full_name": full, "default_branch": r.DefaultBranch,
		"html_url": "https://github.example.test/" + full, "description": r.Description, "archived": r.Archived, "private": r.Private,
		"fork": false, "owner": map[string]string{"login": r.Owner, "type": s.owners[r.Owner]}}
}

func (s *Server) ownerRepos(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		owner := r.PathValue("owner")
		s.mu.Lock()
		if k, ok := s.owners[owner]; !ok || k != kind {
			s.mu.Unlock()
			jsonError(w, http.StatusNotFound, "Not Found")
			return
		}
		var names []string
		for full, rp := range s.repos {
			// Come GitHub: l'elenco di un utente mostra solo i pubblici, anche al proprietario.
			if rp.Owner == owner && (kind != "User" || !rp.Private) {
				names = append(names, full)
			}
		}
		sort.Strings(names)
		var items []map[string]any
		for _, n := range names {
			items = append(items, s.repoJSON(s.repos[n], r.Host))
		}
		s.mu.Unlock()
		paginate(w, r, items)
	}
}

// installationRepos elenca i repository dell'installazione (solo con il token di una
// installazione): qui tutti, privati compresi, come una App installata su «All repositories».
func (s *Server) installationRepos(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	if _, ok := s.tokens[bearer(r)]; !ok {
		s.mu.Unlock()
		jsonError(w, http.StatusForbidden, "This endpoint requires an installation access token")
		return
	}
	names := make([]string, 0, len(s.repos))
	for full := range s.repos {
		names = append(names, full)
	}
	sort.Strings(names)
	items := make([]map[string]any, 0, len(names))
	for _, n := range names {
		items = append(items, s.repoJSON(s.repos[n], r.Host))
	}
	s.mu.Unlock()
	writeJSON(w, map[string]any{"total_count": len(items), "repositories": items})
}

// user è l'utente del token personale; il token di una installazione non ne ha uno.
func (s *Server) user(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	login := s.PATLogins[bearer(r)]
	s.mu.Unlock()
	if login == "" {
		jsonError(w, http.StatusForbidden, "Resource not accessible by integration")
		return
	}
	writeJSON(w, map[string]any{"login": login, "type": "User"})
}

// userRepos elenca i repository dell'utente del token, privati compresi.
func (s *Server) userRepos(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	login := s.PATLogins[bearer(r)]
	if login == "" {
		s.mu.Unlock()
		jsonError(w, http.StatusForbidden, "Resource not accessible by integration")
		return
	}
	var names []string
	for full, rp := range s.repos {
		if rp.Owner == login {
			names = append(names, full)
		}
	}
	sort.Strings(names)
	var items []map[string]any
	for _, n := range names {
		items = append(items, s.repoJSON(s.repos[n], r.Host))
	}
	s.mu.Unlock()
	paginate(w, r, items)
}

func (s *Server) find(w http.ResponseWriter, r *http.Request) *Repo {
	s.mu.Lock()
	rp := s.repos[r.PathValue("owner")+"/"+r.PathValue("repo")]
	s.mu.Unlock()
	if rp == nil {
		jsonError(w, http.StatusNotFound, "Not Found")
	}
	return rp
}

func (s *Server) repo(w http.ResponseWriter, r *http.Request) {
	if rp := s.find(w, r); rp != nil {
		s.mu.Lock()
		defer s.mu.Unlock()
		writeJSON(w, s.repoJSON(rp, r.Host))
	}
}

func (s *Server) releaseJSON(rp *Repo, rel *Release, host string) map[string]any {
	full := rp.Owner + "/" + rp.Name
	assets := []map[string]any{}
	for _, a := range rel.Assets {
		assets = append(assets, map[string]any{"id": a.ID, "name": a.Name, "size": len(a.Data), "content_type": "application/json",
			"updated_at": a.UpdatedAt, "url": host + s.BasePath + "/repos/" + full + "/releases/assets/" + strconv.FormatInt(a.ID, 10)})
	}
	return map[string]any{"id": rel.ID, "tag_name": rel.Tag, "name": rel.Name, "target_commitish": rel.Target, "draft": rel.Draft,
		"prerelease": rel.Prerelease, "created_at": rel.PublishedAt, "published_at": rel.PublishedAt,
		"html_url": "https://github.example.test/" + full + "/releases/tag/" + rel.Tag,
		"author":   map[string]string{"login": rel.Author, "type": "User"}, "assets": assets}
}

func (s *Server) releases(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	var items []map[string]any
	for i := len(rp.Releases) - 1; i >= 0; i-- {
		items = append(items, s.releaseJSON(rp, rp.Releases[i], origin(r)))
	}
	s.mu.Unlock()
	paginate(w, r, items)
}

func (s *Server) releaseByTag(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rel := range rp.Releases {
		if rel.Tag == r.PathValue("tag") {
			writeJSON(w, s.releaseJSON(rp, rel, origin(r)))
			return
		}
	}
	jsonError(w, http.StatusNotFound, "Not Found")
}

func (s *Server) findAsset(rp *Repo, id string) *Asset {
	for _, rel := range rp.Releases {
		for _, a := range rel.Assets {
			if strconv.FormatInt(a.ID, 10) == id {
				return a
			}
		}
	}
	return nil
}

// asset: con Accept application/octet-stream rimanda (302) a un URL "firmato", come GitHub.
func (s *Server) asset(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	a := s.findAsset(rp, r.PathValue("id"))
	s.mu.Unlock()
	if a == nil {
		jsonError(w, http.StatusNotFound, "Not Found")
		return
	}
	if r.Header.Get("Accept") != "application/octet-stream" {
		writeJSON(w, map[string]any{"id": a.ID, "name": a.Name, "size": len(a.Data)})
		return
	}
	sig := base64.RawURLEncoding.EncodeToString([]byte(rp.Owner + "/" + rp.Name))
	http.Redirect(w, r, origin(r)+"/_download/"+strconv.FormatInt(a.ID, 10)+"?sig="+sig, http.StatusFound)
}

func (s *Server) download(w http.ResponseWriter, r *http.Request) {
	// Un URL firmato non vuole altre credenziali: GitHub (e S3) rifiutano Authorization.
	if r.Header.Get("Authorization") != "" {
		jsonError(w, http.StatusBadRequest, "Only one auth mechanism allowed")
		return
	}
	raw, err := base64.RawURLEncoding.DecodeString(r.URL.Query().Get("sig"))
	if err != nil {
		jsonError(w, http.StatusForbidden, "Request has expired")
		return
	}
	s.mu.Lock()
	rp := s.repos[string(raw)]
	var a *Asset
	if rp != nil {
		a = s.findAsset(rp, r.PathValue("id"))
	}
	s.mu.Unlock()
	if a == nil {
		jsonError(w, http.StatusNotFound, "Not Found")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	_, _ = w.Write(a.Data)
}

func (s *Server) deployments(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	var items []map[string]any
	for i := len(rp.Deployments) - 1; i >= 0; i-- {
		d := rp.Deployments[i]
		items = append(items, map[string]any{"id": d.ID, "sha": d.SHA, "ref": d.Ref, "environment": d.Environment, "task": "deploy",
			"payload": d.Payload, "created_at": d.CreatedAt, "creator": map[string]string{"login": "pipeline[bot]"}})
	}
	s.mu.Unlock()
	paginate(w, r, items)
}

func (s *Server) deploymentStatuses(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	var items []map[string]any
	for _, d := range rp.Deployments {
		if strconv.FormatInt(d.ID, 10) != r.PathValue("id") {
			continue
		}
		for i := len(d.Statuses) - 1; i >= 0; i-- {
			st := d.Statuses[i]
			items = append(items, map[string]any{"id": st.ID, "state": st.State, "created_at": st.CreatedAt, "environment": d.Environment})
		}
	}
	s.mu.Unlock()
	paginate(w, r, items)
}

func (s *Server) checkRuns(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	ref := r.PathValue("ref")
	sha := ref
	if b, ok := rp.Branches[ref]; ok {
		sha = b
	}
	items := []map[string]any{}
	for _, c := range rp.Checks[sha] {
		var done any
		concl := any(nil)
		if c.Status == "completed" {
			done = c.CompletedAt
			concl = c.Conclusion
		}
		items = append(items, map[string]any{"id": c.ID, "name": c.Name, "head_sha": sha, "status": c.Status, "conclusion": concl,
			"completed_at": done, "html_url": "https://github.example.test/" + rp.Owner + "/" + rp.Name + "/runs/" + strconv.FormatInt(c.ID, 10),
			"output": map[string]any{"title": c.Name + ": " + c.Conclusion}})
	}
	s.mu.Unlock()
	writeJSON(w, map[string]any{"total_count": len(items), "check_runs": items})
}

func (s *Server) commits(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	branch := r.URL.Query().Get("sha")
	if branch == "" {
		branch = rp.DefaultBranch
	}
	branch = rp.branchOf(branch)
	if r.URL.Query().Get("path") == "" && branch == rp.DefaultBranch {
		writeJSON(w, rp.listCommits(r.URL.Query().Get("since")))
		return
	}
	at, ok := rp.FileCommits[branch+"\x00"+r.URL.Query().Get("path")]
	if !ok {
		writeJSON(w, []any{})
		return
	}
	writeJSON(w, []map[string]any{{"sha": rp.Branches[branch], "commit": map[string]any{"committer": map[string]any{"date": at}}}})
}

func (s *Server) sourceTree(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var tree []map[string]any
	for name, data := range rp.Files[rp.branchOf(r.PathValue("sha"))] {
		tree = append(tree, map[string]any{"type": "blob", "path": name, "size": len(data), "mode": "100644", "sha": blobSHA(data)})
	}
	writeJSON(w, map[string]any{"tree": tree, "truncated": false})
}

// tarball risponde con l'archivio di un commit, con la cartella iniziale che mette GitHub.
func (s *Server) tarball(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	zw := gzip.NewWriter(w)
	tw := tar.NewWriter(zw)
	for name, data := range rp.Files[rp.branchOf(r.PathValue("sha"))] {
		if err := tw.WriteHeader(&tar.Header{Name: r.PathValue("repo") + "-" + r.PathValue("sha")[:7] + "/" + name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(data))}); err != nil {
			panic(err)
		}
		if _, err := tw.Write(data); err != nil {
			panic(err)
		}
	}
	if err := errors.Join(tw.Close(), zw.Close()); err != nil {
		panic(err)
	}
}

func (s *Server) branch(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	s.mu.Lock()
	sha, ok := rp.Branches[r.PathValue("branch")]
	s.mu.Unlock()
	if !ok {
		jsonError(w, http.StatusNotFound, "Branch not found")
		return
	}
	writeJSON(w, map[string]any{"name": r.PathValue("branch"), "commit": map[string]any{"sha": sha}})
}

func (s *Server) contents(w http.ResponseWriter, r *http.Request) {
	rp := s.find(w, r)
	if rp == nil {
		return
	}
	ref := r.URL.Query().Get("ref")
	if ref == "" {
		ref = rp.DefaultBranch
	}
	p := strings.Trim(r.PathValue("path"), "/")
	s.mu.Lock()
	defer s.mu.Unlock()
	files := rp.Files[rp.branchOf(ref)]
	if data, ok := files[p]; ok {
		writeJSON(w, map[string]any{"type": "file", "name": path.Base(p), "path": p, "sha": blobSHA(data), "size": len(data),
			"encoding": "base64", "content": base64.StdEncoding.EncodeToString(data)})
		return
	}
	seen := map[string]bool{}
	var items []map[string]any
	for fp, data := range files {
		rest, ok := strings.CutPrefix(fp, p+"/")
		if p == "" {
			rest, ok = fp, true
		}
		if !ok {
			continue
		}
		name, _, isDir := strings.Cut(rest, "/")
		if seen[name] {
			continue
		}
		seen[name] = true
		full := strings.TrimPrefix(p+"/"+name, "/")
		if isDir {
			items = append(items, map[string]any{"type": "dir", "name": name, "path": full, "sha": "", "size": 0})
		} else {
			items = append(items, map[string]any{"type": "file", "name": name, "path": full, "sha": blobSHA(data), "size": len(data)})
		}
	}
	if len(items) == 0 {
		jsonError(w, http.StatusNotFound, "Not Found")
		return
	}
	sort.Slice(items, func(i, j int) bool { return items[i]["name"].(string) < items[j]["name"].(string) })
	writeJSON(w, items)
}

func blobSHA(b []byte) string {
	sum := sha1.Sum(b)
	return hex.EncodeToString(sum[:])
}

// branchOf accetta un branch o lo sha della sua testa (il connettore legge a un commit
// preciso) e restituisce il branch; il finto GitHub conserva i file solo per branch.
func (r *Repo) branchOf(ref string) string {
	if _, ok := r.Branches[ref]; ok {
		return ref
	}
	for b, sha := range r.Branches {
		if sha == ref {
			return b
		}
	}
	return ref
}
