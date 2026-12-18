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

	"regia/internal/modules/devsecops/connectors/github/ghapi"
)

var publicGitHub = regexp.MustCompile(`^https://github\.com/([a-zA-Z0-9][a-zA-Z0-9-]{0,38}/[a-zA-Z0-9_.-]{1,100})$`)
var commitHash = regexp.MustCompile(`^[0-9a-f]{40}$`)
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

type publicTree struct {
	key     string
	paths   []string
	partial bool
}

// No credentials, no caller-controlled origin, no redirects. Always verify public
// access and HEAD before reusing tree metadata, even on an analysis of a preview.
func (s *Service) publicDiscovery(ctx context.Context, hc *http.Client, name string) (*discoverySource, error) {
	client := *hc
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	get := func(endpoint, accept string, limit int64) ([]byte, error) {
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
	body, err := get(api+"/commits/HEAD", "application/vnd.github.sha", 128)
	if err != nil {
		return nil, err
	}
	sha := strings.TrimSpace(string(body))
	if !commitHash.MatchString(sha) {
		return nil, ErrRepoNotFound
	}
	key := name + "@" + sha
	src := &discoverySource{sha: sha, read: func(file string) ([]byte, error) {
		if !safeDiscoveryPath(file) {
			return nil, ErrRepoNotFound
		}
		raw := url.URL{Scheme: "https", Host: "raw.githubusercontent.com", Path: "/" + name + "/" + sha + "/" + file}
		return get(raw.String(), "*/*", 256*1024)
	}}
	s.mu.Lock()
	for _, t := range s.publicTrees {
		if t.key == key {
			src.paths, src.partial = t.paths, t.partial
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
	s.mu.Lock()
	s.publicTrees = append([]publicTree{{key, src.paths, src.partial}}, s.publicTrees[:min(len(s.publicTrees), 5)]...)
	s.mu.Unlock()
	return src, nil
}
