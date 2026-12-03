package api

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Una richiesta abbandonata dal browser (cambio pagina) non è un errore interno: niente 500
// e niente riga ERROR, anche quando il driver risponde con un errore qualsiasi.
func TestInternalRichiestaAbbandonata(t *testing.T) {
	var buf bytes.Buffer
	s := &Server{log: slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/percorso", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	s.internal(w, r, errors.New("failed to deallocate cached statement(s): conn closed"))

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
	s.internal(w, httptest.NewRequest(http.MethodGet, "/api/v1/percorso", nil), context.Canceled)
	if w.Code != statusClientClosedRequest || strings.Contains(buf.String(), "level=ERROR") {
		t.Fatalf("context.Canceled: stato %d, registro %s", w.Code, buf.String())
	}
}

// Con la richiesta ancora viva, un errore vero resta un 500 registrato come ERROR.
func TestInternalErroreVero(t *testing.T) {
	var buf bytes.Buffer
	s := &Server{log: slog.New(slog.NewTextHandler(&buf, nil))}
	w := httptest.NewRecorder()
	s.internal(w, httptest.NewRequest(http.MethodGet, "/api/v1/percorso", nil), errors.New("guasto"))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("stato = %d, voglio 500", w.Code)
	}
	if !strings.Contains(buf.String(), "level=ERROR") {
		t.Fatalf("manca la riga ERROR: %s", buf.String())
	}
}
