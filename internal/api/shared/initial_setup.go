package shared

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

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
	return tenant.IsInstanceEmpty(ctx, d.Owner)
}

// PrepareInitialSetup crea un codice temporaneo soltanto per un’istanza vuota.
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

// invalidate rende subito inutilizzabile il codice di prima configurazione anche se non riesce a rimuoverne il file.
func (i *InitialSetup) invalidate() {
	i.expires = time.Time{}
	_ = os.Remove(i.path)
}

// Available consente la prima configurazione solo se il codice è valido e il database conferma che l’istanza è vuota.
func (i *InitialSetup) Available(ctx context.Context, d *db.DB) bool {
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

// WithSetupCode conserva il blocco fino al termine della creazione, così due richieste concorrenti
// non possono usare lo stesso codice. Il chiamante lo invalida solo se l’istanza è configurata.
func (s *State) WithSetupCode(w http.ResponseWriter, r *http.Request, code string, create func(invalidate, deny func())) {
	deny := func() {
		WriteProblem(w, r, http.StatusForbidden, "auth.setup_denied", "codice non valido, scaduto o istanza già configurata")
	}
	i := s.Setup
	if i == nil {
		deny()
		return
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	hash := sha256.Sum256([]byte(strings.TrimSpace(code)))
	if !time.Now().Before(i.expires) {
		i.invalidate()
		deny()
		return
	}
	if subtle.ConstantTimeCompare(i.hash[:], hash[:]) != 1 {
		// Non c'è ancora un'organizzazione in cui registrare l'evento: resta nel log del server.
		s.Log.Warn("primo avvio: codice errato", "ip", ClientIP(r), "request_id", RequestID(r.Context()))
		deny()
		return
	}
	create(i.invalidate, deny)
}
