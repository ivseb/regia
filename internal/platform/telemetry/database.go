package telemetry

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
)

func (m *metrics) registerDatabase(app, owner *pgxpool.Pool) {
	for name, pool := range map[string]*pgxpool.Pool{"app": app, "owner": owner} {
		opts := func(nameMetric, help string) prometheus.GaugeOpts {
			return prometheus.GaugeOpts{Namespace: "regia", Name: nameMetric, Help: help, ConstLabels: prometheus.Labels{"pool": name}}
		}
		m.registry.MustRegister(
			prometheus.NewGaugeFunc(opts("pool_in_use", "Connessioni occupate."), func() float64 { return float64(pool.Stat().AcquiredConns()) }),
			prometheus.NewGaugeFunc(opts("pool_idle", "Connessioni disponibili."), func() float64 { return float64(pool.Stat().IdleConns()) }),
			prometheus.NewCounterFunc(prometheus.CounterOpts(opts("pool_wait_seconds_total", "Tempo in attesa di connessioni quando il pool è vuoto.")), func() float64 { return pool.Stat().EmptyAcquireWaitTime().Seconds() }),
		)
	}
	m.registry.MustRegister(newQueues(owner))
}

type queues struct {
	pool        *pgxpool.Pool
	pending, up *prometheus.Desc
}

func newQueues(pool *pgxpool.Pool) *queues {
	return &queues{pool: pool,
		pending: prometheus.NewDesc("regia_queue_pending", "Eventi in attesa di elaborazione o di un nuovo tentativo.", []string{"queue"}, nil),
		up:      prometheus.NewDesc("regia_queue_scrape_success", "Lettura delle code riuscita.", nil, nil)}
}

// Describe dichiara le due metriche delle code: quelle in attesa e l'esito dell'ultima lettura.
func (q *queues) Describe(ch chan<- *prometheus.Desc) { ch <- q.pending; ch <- q.up }

// Collect legge dal database quante notifiche email e webhook aspettano di essere consegnate, con un secondo di tempo; se la lettura fallisce non pubblica uno zero ma segnala il fallimento.
func (q *queues) Collect(ch chan<- prometheus.Metric) {
	// Lo scrape non deve sottrarre a lungo una connessione ai lavori, nemmeno
	// quando il database è saturo. Non pubblicare uno zero se la lettura fallisce.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var email, webhook int64
	// Resta testuale: gira sul pool di sistema, senza transazione né organizzazione (conta le code di tutte),
	// con un limite di tempo proprio; non è una query di un'area.
	err := q.pool.QueryRow(ctx, `select
  (select count(*) from outbox_events where kind='notification.email' and dispatched_at is null),
  (select count(*) from outbox_events where kind='webhook' and dispatched_at is null) +
  (select count(*) from webhook_deliveries where status='pending')`).Scan(&email, &webhook)
	if err != nil {
		ch <- prometheus.MustNewConstMetric(q.up, prometheus.GaugeValue, 0)
		return
	}
	ch <- prometheus.MustNewConstMetric(q.up, prometheus.GaugeValue, 1)
	ch <- prometheus.MustNewConstMetric(q.pending, prometheus.GaugeValue, float64(email), "email")
	ch <- prometheus.MustNewConstMetric(q.pending, prometheus.GaugeValue, float64(webhook), "webhook")
}

// pgx chiama il tracer anche per le transazioni aperte direttamente sul pool.
// Ogni connessione gestisce una sola transazione esterna alla volta.
type poolTracer struct {
	waiting prometheus.Gauge
	tracer  trace.Tracer
	active  sync.Map
}

// PoolTracer restituisce il tracciatore da collegare a un pool del database (pool: «app» o «owner»): conta le connessioni in attesa e traccia le transazioni senza mai registrare SQL né parametri. Restituisce nil se il contesto non ha telemetria attiva.
func PoolTracer(ctx context.Context, pool string) pgx.QueryTracer {
	r := current(ctx)
	if r == nil {
		return nil
	}
	p := &poolTracer{tracer: r.tracer}
	if r.metrics != nil {
		p.waiting = r.metrics.waiting.WithLabelValues(pool)
	}
	return p
}

// TraceAcquireStart conta una richiesta in più tra le connessioni in attesa del pool.
func (p *poolTracer) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	if p.waiting != nil {
		p.waiting.Inc()
	}
	return ctx
}

// TraceAcquireEnd toglie la richiesta dalle connessioni in attesa.
func (p *poolTracer) TraceAcquireEnd(_ context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireEndData) {
	if p.waiting != nil {
		p.waiting.Dec()
	}
}

// TraceQueryStart apre un tracciato per ogni transazione («begin») dentro una richiesta già tracciata; le query singole non creano tracciati e il testo SQL non si registra.
func (p *poolTracer) TraceQueryStart(ctx context.Context, conn *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if p.tracer == nil || !trace.SpanContextFromContext(ctx).IsValid() {
		return ctx
	}
	// Non registrare mai il testo SQL, i parametri o i messaggi di Postgres.
	if data.SQL == "begin" || strings.HasPrefix(data.SQL, "begin ") {
		_, span := p.tracer.Start(ctx, "db.transaction", trace.WithSpanKind(trace.SpanKindClient))
		p.active.Store(conn, span)
	}
	return ctx
}

// TraceQueryEnd segna l'errore sul tracciato della transazione e lo chiude quando la connessione torna fuori transazione.
func (p *poolTracer) TraceQueryEnd(_ context.Context, conn *pgx.Conn, data pgx.TraceQueryEndData) {
	if p.tracer == nil {
		return
	}
	if data.Err != nil {
		if s, ok := p.active.Load(conn); ok {
			s.(trace.Span).SetStatus(codes.Error, "")
		}
	}
	if conn.PgConn().TxStatus() == 'I' || conn.IsClosed() {
		p.finish(conn, data.CommandTag.String() == "ROLLBACK")
	}
}

// TraceRelease chiude, come fallito, il tracciato di una transazione ancora aperta quando la connessione torna al pool.
func (p *poolTracer) TraceRelease(_ *pgxpool.Pool, data pgxpool.TraceReleaseData) {
	p.finish(data.Conn, true)
}

func (p *poolTracer) finish(conn *pgx.Conn, failed bool) {
	if s, ok := p.active.LoadAndDelete(conn); ok {
		span := s.(trace.Span)
		if failed {
			span.SetStatus(codes.Error, "")
		}
		span.End()
	}
}
