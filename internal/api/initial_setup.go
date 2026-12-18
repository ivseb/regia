package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// InitialSetup non contiene il codice in chiaro. Ogni avvio invalida il codice precedente.
type InitialSetup struct {
	mu      sync.Mutex
	hash    [32]byte
	path    string
	expires time.Time
}

func emptyInstance(ctx context.Context, d *db.DB) (bool, error) {
	var empty bool
	err := d.Owner.QueryRow(ctx, "select not exists(select from tenants) and not exists(select from accounts)").Scan(&empty)
	return empty, err
}

func PrepareInitialSetup(ctx context.Context, d *db.DB, dir string) (*InitialSetup, error) {
	empty, err := emptyInstance(ctx, d)
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "keys", "setup.code")
	if !empty {
		_ = os.Remove(path)
		return nil, nil
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	code := base64.RawURLEncoding.EncodeToString(raw[:])
	f, err := os.CreateTemp(filepath.Dir(path), ".setup-*")
	if err != nil {
		return nil, err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(code + "\n")
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}
	if err = os.Rename(f.Name(), path); err != nil {
		return nil, err
	}
	i := &InitialSetup{path: path, hash: sha256.Sum256([]byte(code)), expires: time.Now().Add(time.Hour)}
	// Scaduto, il codice sparisce anche dal disco, pure se nessuno prova più a usarlo.
	time.AfterFunc(time.Hour, func() {
		i.mu.Lock()
		defer i.mu.Unlock()
		if !i.expires.IsZero() && !time.Now().Before(i.expires) {
			i.invalidate()
		}
	})
	return i, nil
}

func (i *InitialSetup) invalidate() {
	i.expires = time.Time{}
	_ = os.Remove(i.path)
}
func (i *InitialSetup) available(ctx context.Context, d *db.DB) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.expires.IsZero() {
		return false
	}
	empty, err := emptyInstance(ctx, d)
	if err != nil {
		return false
	}
	if !empty || time.Now().After(i.expires) {
		i.invalidate()
		return false
	}
	return true
}

var setupSlug = regexp.MustCompile("^[a-z0-9][a-z0-9-]{1,62}$")

func (s *Server) initialSetup(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code, Name, Slug, Language, Currency, Email, Password string }
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	if !decodeJSON(w, r, &in) {
		return
	}
	deny := func() {
		writeProblem(w, r, http.StatusForbidden, "auth.setup_denied", "codice non valido, scaduto o istanza già configurata")
	}
	i := s.setup
	if i == nil {
		deny()
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	hash := sha256.Sum256([]byte(strings.TrimSpace(in.Code)))
	if !time.Now().Before(i.expires) {
		i.invalidate()
		deny()
		return
	}
	if subtle.ConstantTimeCompare(i.hash[:], hash[:]) != 1 {
		// Non c'è ancora un'organizzazione in cui registrare l'evento: resta nel log del server.
		s.log.Warn("primo avvio: codice errato", "ip", clientIP(r), "request_id", requestID(r.Context()))
		deny()
		return
	}
	in.Email = strings.TrimSpace(in.Email)
	in.Name = strings.TrimSpace(in.Name)
	addr, err := mail.ParseAddress(in.Email)
	if err != nil || addr.Address != in.Email || in.Name == "" || utf8.RuneCountInString(in.Name) > 120 || !setupSlug.MatchString(in.Slug) || !currencyRe.MatchString(in.Currency) || (in.Language != "it" && in.Language != "en") || auth.ValidatePassword(in.Password) != nil {
		writeProblem(w, r, 422, "auth.setup_fields", "controlla nome, identificativo, lingua, valuta, email e password")
		return
	}
	_, err = tenant.Create(r.Context(), s.db, tenant.CreateInput{FirstInstance: true, Slug: in.Slug, Name: in.Name, Language: in.Language, BaseCurrency: in.Currency, AdminEmail: in.Email, AdminPassword: in.Password, Provision: Provisioners()})
	if errors.Is(err, tenant.ErrInitialized) {
		i.invalidate()
		deny()
		return
	}
	if err != nil {
		s.internal(w, r, err)
		return
	}
	i.invalidate()
	w.WriteHeader(http.StatusNoContent)
}
