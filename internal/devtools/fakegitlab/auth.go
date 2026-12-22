//go:build devtools

package fakegitlab

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

func origin(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return scheme + "://" + r.Host
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"message": msg})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func token(r *http.Request) string {
	if t := r.Header.Get("PRIVATE-TOKEN"); t != "" {
		return t
	}
	if a, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
		return strings.TrimSpace(a)
	}
	return ""
}

// authed controlla il token, applica i limiti di velocità e gli errori iniettati.
func (s *Server) authed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, r.Method+" "+r.URL.RequestURI())
		rel := strings.TrimPrefix(r.URL.Path, s.BasePath)
		for i, f := range s.failNext {
			if strings.HasPrefix(rel, f.prefix) {
				s.failNext = append(s.failNext[:i], s.failNext[i+1:]...)
				s.mu.Unlock()
				if f.retryAfter > 0 {
					w.Header().Set("Retry-After", strconv.Itoa(f.retryAfter))
				}
				jsonError(w, f.status, "errore simulato")
				return
			}
		}
		if _, ok := s.Tokens[token(r)]; !ok || token(r) == "" {
			s.mu.Unlock()
			jsonError(w, http.StatusUnauthorized, "401 Unauthorized")
			return
		}
		if s.Limit > 0 {
			now := s.Now()
			if s.resetAt.IsZero() || now.After(s.resetAt) {
				s.remaining, s.resetAt = s.Limit, now.Add(s.ResetEvery)
			}
			if s.remaining <= 0 {
				reset := s.resetAt
				s.mu.Unlock()
				w.Header().Set("RateLimit-Limit", strconv.Itoa(s.Limit))
				w.Header().Set("RateLimit-Remaining", "0")
				w.Header().Set("RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
				w.Header().Set("Retry-After", strconv.Itoa(int(reset.Sub(now).Seconds())+1))
				jsonError(w, http.StatusTooManyRequests, "Retry later")
				return
			}
			s.remaining--
			w.Header().Set("RateLimit-Limit", strconv.Itoa(s.Limit))
			w.Header().Set("RateLimit-Remaining", strconv.Itoa(s.remaining))
			w.Header().Set("RateLimit-Reset", strconv.FormatInt(s.resetAt.Unix(), 10))
		}
		defer s.mu.Unlock()
		h(w, r)
	}
}

func (s *Server) version(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{"version": s.Version, "revision": "abcdef12", "enterprise": strings.HasSuffix(s.Version, "-ee")})
}

func (s *Server) tokenSelf(w http.ResponseWriter, r *http.Request) {
	if s.NoTokenInfo {
		jsonError(w, http.StatusNotFound, "404 Not Found")
		return
	}
	t := s.Tokens[token(r)]
	var exp any
	if t.ExpiresAt != "" {
		exp = t.ExpiresAt
	}
	writeJSON(w, map[string]any{"id": 9, "name": t.Name, "revoked": t.Revoked, "active": !t.Revoked, "scopes": t.Scopes, "expires_at": exp})
}

func (s *Server) group(w http.ResponseWriter, r *http.Request) {
	full := r.PathValue("id")
	if !s.groups[full] {
		jsonError(w, http.StatusNotFound, "404 Group Not Found")
		return
	}
	writeJSON(w, map[string]any{"id": 1, "name": full[strings.LastIndex(full, "/")+1:], "full_path": full})
}
