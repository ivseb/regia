package github

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

var publicGitHub = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_.-]{1,100})$`)
var commitHash = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ErrDiscoveryQuota: GitHub pubblico ha rifiutato per il limite di richieste senza credenziali; la ricerca si ripete più tardi.
var ErrDiscoveryQuota = errors.New("limite delle richieste a GitHub pubblico raggiunto")

// A URL explicitly opts in to public GitHub. Never send a private connector's
// repository name to github.com when that connector cannot be reached.
func PublicDiscoveryRepo(raw string) (string, bool) {
	m := publicGitHub.FindStringSubmatch(raw)
	if m == nil || strings.HasSuffix(raw, "/.") || strings.HasSuffix(raw, "/..") {
		return "", false
	}
	return m[1], true
}

// La quota anonima di GitHub (60 richieste l'ora per indirizzo) è dell'intera istanza: ogni organizzazione ne
// usa al più publicTenantQuota, così una sola non la esaurisce per tutte. La cache tiene publicTreeCache alberi.
const (
	publicTenantQuota = 20
	publicTreeCache   = 5
)

type publicUse struct {
	since time.Time
	count int
}

// takePublic conta una richiesta all'API pubblica per l'organizzazione; false se ha finito la sua parte.
func (s *Service) takePublic(tenant string) bool {
	now := time.Now()
	if s.o.Now != nil {
		now = s.o.Now()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.publicUse == nil {
		s.publicUse = map[string]publicUse{}
	}
	u := s.publicUse[tenant]
	if now.Sub(u.since) >= time.Hour {
		u = publicUse{since: now}
	}
	if u.count >= publicTenantQuota {
		return false
	}
	u.count++
	s.publicUse[tenant] = u
	return true
}

type publicTree struct {
	blobs   map[string]string
	key     string
	paths   []string
	partial bool
}

// No credentials, no caller-controlled origin, no redirects. Always verify public
// access and HEAD before reusing tree metadata, even on an analysis of a preview.
func (s *Service) publicDiscovery(ctx context.Context, hc *http.Client, tenant, name string) (*discoverySource, error) {
	return s.readPublic(ctx, hc, tenant, name, "HEAD")
}

func (s *Service) readPublic(ctx context.Context, hc *http.Client, tenant, name, ref string) (*discoverySource, error) {
	client := *hc
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	get := func(endpoint, accept string, limit int64) ([]byte, error) {
		// I file grezzi (raw.githubusercontent.com) non consumano la quota dell'API.
		if strings.HasPrefix(endpoint, "https://api.github.com/") && !s.takePublic(tenant) {
			return nil, ErrDiscoveryQuota
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", accept)
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		defer res.Body.Close()
		if res.StatusCode == 429 || res.StatusCode == 403 && res.Header.Get("X-RateLimit-Remaining") == "0" {
			return nil, ErrDiscoveryQuota
		}
		if res.StatusCode != http.StatusOK {
			return nil, ErrRepoNotFound
		}
		body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
		if err != nil || int64(len(body)) > limit {
			return nil, ErrRepoNotFound
		}
		return body, nil
	}
	api := "https://api.github.com/repos/" + name
	body, err := get(api+"/commits/"+url.PathEscape(ref), "application/vnd.github.sha", 128)
	if err != nil {
		return nil, err
	}
	sha := strings.TrimSpace(string(body))
	if !commitHash.MatchString(sha) {
		return nil, ErrRepoNotFound
	}
	key := name + "@" + sha
	src := &discoverySource{sha: sha, read: func(file string) ([]byte, error) {
		if workflowPath.MatchString(file) || !safeDiscoveryPath(file) {
			return nil, ErrRepoNotFound
		}
		raw := url.URL{Scheme: "https", Host: "raw.githubusercontent.com", Path: "/" + name + "/" + sha + "/" + file}
		return get(raw.String(), "*/*", 256*1024)
	}}
	s.mu.Lock()
	for _, t := range s.publicTrees {
		if t.key == key {
			src.paths, src.partial, src.blobs = t.paths, t.partial, t.blobs
			s.mu.Unlock()
			return src, nil
		}
	}
	s.mu.Unlock()
	b, err := get(api+"/git/trees/"+sha+"?recursive=1", "application/vnd.github+json", 12<<20)
	if err != nil {
		return nil, err
	}
	var tree ghapi.SourceTree
	if err = json.Unmarshal(b, &tree); err != nil {
		return nil, err
	}
	src.paths, src.partial = tree.Files()
	src.blobs = tree.Blobs()
	s.mu.Lock()
	s.publicTrees = append([]publicTree{{src.blobs, key, src.paths, src.partial}}, s.publicTrees[:min(len(s.publicTrees), publicTreeCache-1)]...)
	s.mu.Unlock()
	return src, nil
}
