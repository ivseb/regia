// Package telemetry raccoglie misure e tracce del singolo processo. Il contesto
// le porta ai lavori e alle richieste senza registri globali condivisi fra istanze.
package telemetry

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type contextKey struct{}

// Runtime è la telemetria di un processo: metriche Prometheus, tracce OTLP e il server che le espone. Viaggia nel contesto, non in variabili globali.
type Runtime struct {
	metrics  *metrics
	listener net.Listener
	server   *http.Server
	traces   *sdktrace.TracerProvider
	tracer   trace.Tracer
}

func current(ctx context.Context) *Runtime {
	r, _ := ctx.Value(contextKey{}).(*Runtime)
	return r
}

// Open riserva la porta prima di aprire il database e avvia l'esportatore
// OTLP solo se configurato. Le opzioni OTEL_* sono lette direttamente dall'SDK.
func Open(ctx context.Context, address, endpoint string) (context.Context, *Runtime, error) {
	if address == "" && endpoint == "" {
		return ctx, nil, nil
	}
	r := &Runtime{}
	if address != "" {
		addr, err := netip.ParseAddrPort(address)
		if err != nil || addr.Addr() != netip.MustParseAddr("127.0.0.1") {
			return ctx, nil, errors.New("REGIA_METRICS_ADDR richiede 127.0.0.1:porta")
		}
		r.listener, err = net.Listen("tcp4", address)
		if err != nil {
			return ctx, nil, fmt.Errorf("listener delle metriche: %w", err)
		}
		r.metrics = newMetrics()
	}
	if endpoint != "" {
		exporter, err := otlptracehttp.New(ctx, otlptracehttp.WithEndpointURL(endpoint))
		if err != nil {
			r.Close()
			return ctx, nil, errors.New("inizializzazione delle tracce OTLP non riuscita")
		}
		r.traces = sdktrace.NewTracerProvider(sdktrace.WithBatcher(exporter))
		r.tracer = r.traces.Tracer("regia")
	}
	return context.WithValue(ctx, contextKey{}, r), r, nil
}

// Serve pubblica solo le metriche e solo sul listener dedicato.
func (r *Runtime) Serve(app, owner *pgxpool.Pool, log *slog.Logger) {
	if r == nil || r.listener == nil {
		return
	}
	m := r.metrics
	if app != nil && owner != nil {
		m.registerDatabase(app, owner)
	}
	mux := http.NewServeMux()
	mux.Handle("GET /metrics", promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{MaxRequestsInFlight: 2}))
	r.server = &http.Server{Handler: mux, ReadHeaderTimeout: 5 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second}
	log.Info("metriche attive", "addr", r.listener.Addr().String())
	go func() {
		if err := r.server.Serve(r.listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("listener delle metriche interrotto")
		}
	}()
}

// Close attende gli ultimi invii senza ritardare indefinitamente lo spegnimento.
func (r *Runtime) Close() {
	if r == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if r.server != nil {
		_ = r.server.Shutdown(ctx)
	} else if r.listener != nil {
		_ = r.listener.Close()
	}
	if r.traces != nil {
		_ = r.traces.Shutdown(ctx)
	}
}

// Address restituisce l'indirizzo effettivo, anche con una porta assegnata dal sistema.
func (r *Runtime) Address() string {
	if r == nil || r.listener == nil {
		return ""
	}
	return r.listener.Addr().String()
}
