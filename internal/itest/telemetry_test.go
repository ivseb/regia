//go:build devtools

package itest

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"

	"regia/internal/engine/notify"
	"regia/internal/platform/db"
	"regia/internal/platform/telemetry"
)

const telemetryMarker = "private-test-marker"

type testCollector struct {
	mu    sync.Mutex
	spans map[string]*tracepb.Span
}

func (c *testCollector) receive(t *testing.T) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		var payload collector.ExportTraceServiceRequest
		if err != nil || r.URL.Path != "/v1/traces" || proto.Unmarshal(raw, &payload) != nil {
			t.Error("richiesta OTLP non valida")
			w.WriteHeader(400)
			return
		}
		if bytes.Contains(raw, []byte(telemetryMarker)) {
			t.Error("dato riservato in una traccia")
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, res := range payload.ResourceSpans {
			for _, scope := range res.ScopeSpans {
				for _, s := range scope.Spans {
					c.spans[s.Name] = s
				}
			}
		}
		w.Header().Set("Content-Type", "application/x-protobuf")
		w.WriteHeader(200)
	}
}

func TestTelemetryDatabaseAndProviders(t *testing.T) {
	needDB(t)
	receiver := &testCollector{spans: map[string]*tracepb.Span{}}
	endpoint := httptest.NewServer(receiver.receive(t))
	defer endpoint.Close()
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", endpoint.URL)
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", endpoint.URL+"/v1/traces")
	t.Setenv("OTEL_TRACES_SAMPLER", "always_on")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_COMPRESSION", "none")
	ctx, obs, err := telemetry.Open(t.Context(), "127.0.0.1:0", endpoint.URL+"/v1/traces")
	if err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(ctx, testPG.OwnerURL(), testPG.AppURL())
	if err != nil {
		obs.Close()
		t.Fatal(err)
	}
	defer d.Close()
	obs.Serve(d.App, d.Owner, slog.New(slog.DiscardHandler))
	func() {
		defer obs.Close()
		checkPoolMetrics(t, obs.Address())
		ctx, finish := telemetry.Request(ctx, "GET", "/items/{id}")
		defer finish(200, time.Millisecond)
		if err := d.Global(ctx, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, "select $1::text /* "+telemetryMarker+" */", telemetryMarker)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		provider := httptest.NewServer(http.NotFoundHandler())
		defer provider.Close()
		for _, name := range []string{"ai", "github", "gitlab", "servicenow"} {
			client := &http.Client{}
			telemetry.Instrument(client, name)
			req, err := http.NewRequestWithContext(ctx, "GET", provider.URL+"/"+telemetryMarker, nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
		}
		if err := (notify.SMTPSender{}).Send(ctx, telemetryMarker, "", ""); err == nil {
			t.Fatal("atteso rifiuto prima della connessione SMTP")
		}
	}()
	receiver.assertChildren(t)
}

func (c *testCollector) assertChildren(t *testing.T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	root := c.spans["GET /items/{id}"]
	if root == nil {
		t.Fatal("span della richiesta mancante")
	}
	for _, name := range []string{"db.transaction", "ai", "github", "gitlab", "servicenow", "smtp"} {
		child := c.spans[name]
		if child == nil || !bytes.Equal(child.ParentSpanId, root.SpanId) || !bytes.Equal(child.TraceId, root.TraceId) {
			t.Errorf("span figlio mancante: %s", name)
		}
	}
}

func checkPoolMetrics(t *testing.T, addr string) {
	t.Helper()
	res, err := http.Get("http://" + addr + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, metric := range []string{`regia_pool_in_use{pool="app"}`, `regia_pool_idle{pool="owner"}`, `regia_pool_waiting{pool="app"}`, `regia_pool_wait_seconds_total{pool="owner"}`, "regia_queue_scrape_success 1", `regia_queue_pending{queue="webhook"}`, `regia_queue_pending{queue="email"}`} {
		if !strings.Contains(string(data), metric) {
			t.Errorf("metrica mancante: %s", metric)
		}
	}
}
