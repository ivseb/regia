package shared

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

// Una richiesta abbandonata dal browser (cambio pagina) non è un errore interno: niente 500
// e niente riga ERROR, anche quando il driver risponde con un errore qualsiasi.
func TestInternalAbandonedRequest(t *testing.T) {
	var buf bytes.Buffer
	s := &State{Log: slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/percorso", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	s.Internal(w, r, errors.New("failed to deallocate cached statement(s): conn closed"))

	if w.Code != statusClientClosedRequest {
		t.Fatalf("stato = %d, voglio %d", w.Code, statusClientClosedRequest)
	}
	log := buf.String()
	if strings.Contains(log, "level=ERROR") || strings.Contains(log, "errore interno") {
		t.Fatalf("la richiesta abbandonata è finita tra gli errori: %s", log)
	}
	if !strings.Contains(log, "richiesta annullata dal client") {
		t.Fatalf("manca la riga della richiesta annullata: %s", log)
	}

	// context.Canceled arrivato da sotto, anche con il contesto della richiesta ancora vivo.
	buf.Reset()
	w = httptest.NewRecorder()
	s.Internal(w, httptest.NewRequest(http.MethodGet, "/api/v1/percorso", nil), context.Canceled)
	if w.Code != statusClientClosedRequest || strings.Contains(buf.String(), "level=ERROR") {
		t.Fatalf("context.Canceled: stato %d, registro %s", w.Code, buf.String())
	}
}

// Con la richiesta ancora viva, un errore vero resta un 500 registrato come ERROR.
func TestInternalRealError(t *testing.T) {
	var buf bytes.Buffer
	s := &State{Log: slog.New(slog.NewTextHandler(&buf, nil))}
	w := httptest.NewRecorder()
	s.Internal(w, httptest.NewRequest(http.MethodGet, "/api/v1/percorso", nil), errors.New("guasto"))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("stato = %d, voglio 500", w.Code)
	}
	if !strings.Contains(buf.String(), "level=ERROR") {
		t.Fatalf("manca la riga ERROR: %s", buf.String())
	}
}

// Il server può avere annullato l'istruzione per il limite di tempo o per
// la disconnessione del client. Lo stato della richiesta distingue i due casi.
func TestInternalQueryCanceled(t *testing.T) {
	s := &State{Log: slog.Default()}
	err := &pgconn.PgError{Code: "57014"}
	r := httptest.NewRequest(http.MethodGet, "/api/v1/test", nil)
	w := httptest.NewRecorder()
	s.Internal(w, r, err)
	if w.Code != http.StatusServiceUnavailable || w.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("interruzione del database: %d %v", w.Code, w.Header())
	}
	ctx, cancel := context.WithCancel(r.Context())
	cancel()
	w = httptest.NewRecorder()
	s.Internal(w, r.WithContext(ctx), err)
	if w.Code != statusClientClosedRequest {
		t.Fatalf("richiesta annullata: %d", w.Code)
	}
}
