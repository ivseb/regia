package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"regia/internal/api/shared"
	"regia/internal/platform/telemetry"
)

func TestRequestTelemetryUsesRoutePattern(t *testing.T) {
	const secret = "synthetic-private-marker"
	const route = "/items/{id}"
	ctx, obs, err := telemetry.Open(t.Context(), "127.0.0.1:0", "")
	if err != nil {
		t.Fatal(err)
	}
	defer obs.Close()
	obs.Serve(nil, nil, slog.New(slog.DiscardHandler))
	var logs bytes.Buffer
	s := &Server{State: &shared.State{Log: slog.New(slog.NewJSONHandler(&logs, nil))}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+route, func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") != secret {
			t.Error("richiesta inattesa")
		}
		w.WriteHeader(http.StatusCreated)
	})
	// I middleware di autenticazione passano al mux una copia della richiesta.
	handler := s.Base(mux, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		shared.SetRequestActor(r.Context(), "tenant-id", "member-id")
		mux.ServeHTTP(w, r.Clone(r.Context()))
	}))
	w := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(ctx, "POST", "/items/"+secret+"?q="+secret, strings.NewReader(secret))
	req.Header.Set("X-Request-Id", secret)
	req.Header.Set("Authorization", "Bearer "+secret)
	handler.ServeHTTP(w, req)
	var m map[string]any
	if err := json.Unmarshal(logs.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["request_id"] == "" || m["request_id"] != w.Header().Get("X-Request-Id") || m["route"] != route || m["status"] != float64(201) || m["tenant_id"] != "tenant-id" || m["member_id"] != "member-id" || m["duration_ms"] == nil {
		t.Fatal("registrazione della richiesta incompleta")
	}
	resp, err := http.Get("http://" + obs.Address() + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	metrics, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(logs.String(), secret) || bytes.Contains(metrics, []byte(secret)) {
		t.Fatal("dato riservato in osservabilità")
	}
	for line := range strings.SplitSeq(string(metrics), "\n") {
		if strings.HasPrefix(line, "regia_http_requests_total{") || strings.HasPrefix(line, "regia_http_request_duration_seconds_count{") {
			t.Log(line)
		}
	}
	for _, key := range []string{"regia_http_requests_total", `route="/items/{id}"`, `method="POST"`, `status_class="2xx"`, "regia_http_request_duration_seconds_count"} {
		if !bytes.Contains(metrics, []byte(key)) {
			t.Errorf("metrica mancante: %s", key)
		}
	}
}

func TestRequestTelemetryPanicAndUnknownMethod(t *testing.T) {
	var logs bytes.Buffer
	s := &Server{State: &shared.State{Log: slog.New(slog.NewJSONHandler(&logs, nil))}}
	mux := http.NewServeMux()
	mux.HandleFunc("/items/{id}", func(_ http.ResponseWriter, r *http.Request) { panic(r.PathValue("id")) })
	w := httptest.NewRecorder()
	s.Base(mux, mux).ServeHTTP(w, httptest.NewRequest("PRIVATE", "/items/PRIVATE", nil))
	if w.Code != 500 || strings.Contains(logs.String(), "PRIVATE") || !strings.Contains(logs.String(), `"status":500`) {
		t.Fatal("il panic deve essere registrato senza dati della richiesta")
	}
}

func TestServerLogRedactsProviderErrors(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&logs, &slog.HandlerOptions{ReplaceAttr: telemetry.LogAttribute}))
	log.Error("invio", "error", errors.New("private-address@example.test"), "email", "private-address@example.test", "element_id", "private-value")
	if strings.Contains(logs.String(), "private-") || !strings.Contains(logs.String(), "error_type") {
		t.Fatal("dati sensibili nei log di errore")
	}
}
