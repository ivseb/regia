package telemetry

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestMetricsLoopbackOnly(t *testing.T) {
	for _, address := range []string{"0.0.0.0:0", ":0", "localhost:0", "[::1]:0", "192.0.2.1:0"} {
		if _, r, err := Open(t.Context(), address, false); err == nil {
			r.Close()
			t.Fatalf("accettato %q", address)
		}
	}
	_, r, err := Open(t.Context(), "127.0.0.1:0", false)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.Serve(nil, nil, slog.New(slog.DiscardHandler))
	host, port, err := net.SplitHostPort(r.Address())
	if err != nil || host != "127.0.0.1" {
		t.Fatal("ascolto non locale")
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	for _, addr := range addrs {
		ip, _, err := net.ParseCIDR(addr.String())
		if err != nil || ip.To4() == nil || ip.IsLoopback() {
			continue
		}
		conn, err := net.DialTimeout("tcp4", net.JoinHostPort(ip.String(), port), time.Second)
		if err == nil {
			conn.Close()
			t.Fatal("porta raggiungibile da un indirizzo non locale")
		}
		break
	}
}

func TestMetricsJobsAndQueues(t *testing.T) {
	ctx, r, err := Open(t.Context(), "127.0.0.1:0", false)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	r.Serve(nil, nil, slog.New(slog.DiscardHandler))
	failure := errors.New("errore di prova")
	n, err := Run(ctx, "mail", func(context.Context) (int, error) { return 3, failure })
	if n != 3 || !errors.Is(err, failure) {
		t.Fatal("risultato del lavoro modificato")
	}
	done := Delivery(ctx, "email")
	Delivery(ctx, "webhook")(true)
	resp, err := http.Get("http://" + r.Address() + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	done(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{`regia_job_runs_total{worker="mail"} 1`, `regia_job_items_total{worker="mail"} 3`, `regia_job_errors_total{worker="mail"} 1`, `regia_job_duration_seconds_count{worker="mail"} 1`, `regia_queue_attempts_total{queue="webhook"} 1`, `regia_queue_in_flight{queue="email"} 1`, `regia_queue_errors_total{queue="webhook"} 1`, "go_goroutines", "go_gc_duration_seconds", "go_memstats_alloc_bytes"} {
		if !strings.Contains(string(data), m) {
			t.Errorf("metrica assente: %s", m)
		}
	}
}

func TestTelemetryOffByDefault(t *testing.T) {
	ctx, r, err := Open(t.Context(), "", false)
	if err != nil || r != nil || PoolTracer(ctx, "owner") != nil {
		t.Fatal("osservabilità attiva senza configurazione")
	}
	_, finish := Request(ctx, "GET", "/healthz")
	finish(200, time.Millisecond)
	Job(ctx, "job")(1, nil)
	Delivery(ctx, "email")(false)
	r.Close()
}
