package shared

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Un codice scaduto non apre l'istanza e sparisce dal disco al primo tentativo.
func TestInitialSetupExpiredRemovesCode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "setup.code")
	if err := os.WriteFile(path, []byte("codice\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &State{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Setup: &InitialSetup{path: path, expires: time.Now().Add(-time.Minute)}}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/setup", strings.NewReader(`{"code":"codice"}`))
	req.Header.Set("Content-Type", "application/json")
	s.WithSetupCode(rec, req, "codice", func(_, _ func()) { t.Fatal("codice scaduto accettato") })
	if rec.Code != http.StatusForbidden {
		t.Fatalf("codice scaduto accettato: %d", rec.Code)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("il codice scaduto resta su disco")
	}
}
