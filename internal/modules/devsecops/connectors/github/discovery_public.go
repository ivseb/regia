package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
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

// publicTenantQuota è quanta parte usa un'organizzazione della quota anonima di GitHub (60 richieste l'ora per
// indirizzo), che è dell'intera istanza: così una sola non la esaurisce per tutte.
const publicTenantQuota = 20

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

// publicGet legge da GitHub pubblico senza credenziali. I file grezzi non consumano la quota dell'API.
func (s *Service) publicGet(ctx context.Context, client *http.Client, tenant, endpoint, accept string, limit int64) ([]byte, error) {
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
	if res.StatusCode == http.StatusTooManyRequests || res.StatusCode == http.StatusForbidden && res.Header.Get("X-RateLimit-Remaining") == "0" {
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

// publicHead trova il commit a cui punta un ramo o HEAD di un repository pubblico.
func (s *Service) publicHead(ctx context.Context, client *http.Client, tenant, name, ref string) (string, error) {
	body, err := s.publicGet(ctx, client, tenant, "https://api.github.com/repos/"+name+"/commits/"+url.PathEscape(ref), "application/vnd.github.sha", 128)
	if err != nil {
		return "", err
	}
	sha := strings.TrimSpace(string(body))
	if !commitHash.MatchString(sha) {
		return "", ErrRepoNotFound
	}
	return sha, nil
}
