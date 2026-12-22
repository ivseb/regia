//go:build devtools

package fakegithub

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// origin è schema e host con cui il client ha raggiunto il finto GitHub.
func origin(r *http.Request) string {
	if r.TLS != nil {
		return "https://" + r.Host
	}
	return "http://" + r.Host
}

func jsonError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"message": msg, "documentation_url": "https://docs.github.com/rest"})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func bearer(r *http.Request) string {
	t, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if t == "" {
		t, _ = strings.CutPrefix(r.Header.Get("Authorization"), "token ")
	}
	return strings.TrimSpace(t)
}

// appOnly richiede il JWT di una App (quella principale o una creata con il manifest).
func (s *Server) appOnly(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, ok := s.jwtApp(r); !ok {
			jsonError(w, http.StatusUnauthorized, "A JSON web token could not be decoded")
			return
		}
		h(w, r)
	}
}

// authed richiede un token di installazione valido o un PAT; count consuma il limite.
func (s *Server) authed(count bool, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := bearer(r)
		s.mu.Lock()
		exp, isInst := s.tokens[tok]
		valid := (isInst && exp.After(s.Now())) || s.PATs[tok]
		now := s.Now()
		if s.resetAt.IsZero() || !now.Before(s.resetAt) {
			s.remaining = s.Limit
			s.resetAt = now.Add(s.ResetEvery)
		}
		limited := false
		if valid && count {
			if s.remaining <= 0 {
				limited = true
			} else {
				s.remaining--
			}
		}
		rem, reset, lim := s.remaining, s.resetAt, s.Limit
		s.mu.Unlock()
		if !valid {
			jsonError(w, http.StatusUnauthorized, "Bad credentials")
			return
		}
		w.Header().Set("X-RateLimit-Limit", strconv.Itoa(lim))
		w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(rem))
		w.Header().Set("X-RateLimit-Used", strconv.Itoa(lim-rem))
		w.Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
		w.Header().Set("X-RateLimit-Resource", "core")
		if s.PATs[tok] {
			w.Header().Set("X-OAuth-Scopes", "repo, read:org")
		}
		if limited {
			jsonError(w, http.StatusForbidden, "API rate limit exceeded for installation.")
			return
		}
		h(w, r)
	}
}

func (s *Server) accessToken(w http.ResponseWriter, r *http.Request) {
	appID, ok := s.jwtApp(r)
	if !ok {
		jsonError(w, http.StatusUnauthorized, "A JSON web token could not be decoded")
		return
	}
	perms, found := s.installationOf(appID, r.PathValue("id"))
	if !found {
		jsonError(w, http.StatusNotFound, "Not Found")
		return
	}
	s.mu.Lock()
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	tok := "ghs_" + hex.EncodeToString(b)
	exp := s.Now().Add(s.TokenTTL).UTC().Truncate(time.Second)
	s.tokens[tok] = exp
	if appID != s.AppID {
		s.tokenPerms[tok] = perms
	}
	s.issued++
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	_ = json.NewEncoder(w).Encode(map[string]any{"token": tok, "expires_at": exp, "permissions": perms})
}

func (s *Server) app(w http.ResponseWriter, r *http.Request) {
	appID, _ := s.jwtApp(r)
	slug, name := "regia-finto", s.AppName
	if x := s.ExtraApp(appID); x != nil {
		slug, name = x.Slug, x.Name
	}
	id, _ := strconv.ParseInt(appID, 10, 64)
	writeJSON(w, map[string]any{"id": id, "slug": slug, "name": name, "owner": map[string]string{"login": "esempio", "type": "Organization"}})
}

func (s *Server) installation(w http.ResponseWriter, r *http.Request) {
	appID, _ := s.jwtApp(r)
	perms, ok := s.installationOf(appID, r.PathValue("id"))
	if !ok {
		jsonError(w, http.StatusNotFound, "Not Found")
		return
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	sel := "all"
	if appID != s.AppID {
		sel = "selected"
	}
	writeJSON(w, map[string]any{"id": id, "account": map[string]string{"login": "esempio", "type": "Organization"},
		"repository_selection": sel, "permissions": perms})
}

func (s *Server) rateLimit(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	rem, reset, lim := s.remaining, s.resetAt, s.Limit
	s.mu.Unlock()
	writeJSON(w, map[string]any{"resources": map[string]any{"core": map[string]any{"limit": lim, "remaining": rem, "used": lim - rem, "reset": reset.Unix()}}})
}

func (s *Server) owner(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		k, ok := s.owners[r.PathValue("owner")]
		s.mu.Unlock()
		if !ok || k != kind {
			jsonError(w, http.StatusNotFound, "Not Found")
			return
		}
		writeJSON(w, map[string]any{"login": r.PathValue("owner"), "type": kind})
	}
}
