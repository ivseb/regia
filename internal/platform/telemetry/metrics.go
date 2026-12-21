package telemetry

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

type metrics struct {
	registry                  *prometheus.Registry
	requests                  *prometheus.CounterVec
	duration                  *prometheus.HistogramVec
	jobRuns, jobErrors, items *prometheus.CounterVec
	jobDuration               *prometheus.HistogramVec
	attempts, failures        *prometheus.CounterVec
	inFlight, waiting         *prometheus.GaugeVec
}

func newMetrics() *metrics {
	httpLabels := []string{"method", "route", "status_class"}
	m := &metrics{registry: prometheus.NewRegistry()}
	m.registry.MustRegister(collectors.NewGoCollector())
	counter := func(name, help string, labels ...string) *prometheus.CounterVec {
		v := prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: "regia", Name: name, Help: help}, labels)
		m.registry.MustRegister(v)
		return v
	}
	gauge := func(name, help, label string) *prometheus.GaugeVec {
		v := prometheus.NewGaugeVec(prometheus.GaugeOpts{Namespace: "regia", Name: name, Help: help}, []string{label})
		m.registry.MustRegister(v)
		return v
	}
	m.requests = counter("http_requests_total", "Richieste HTTP completate.", httpLabels...)
	m.duration = prometheus.NewHistogramVec(prometheus.HistogramOpts{Namespace: "regia", Name: "http_request_duration_seconds", Help: "Durata delle richieste HTTP."}, httpLabels)
	m.jobRuns = counter("job_runs_total", "Esecuzioni dei lavori periodici.", "worker")
	m.jobErrors = counter("job_errors_total", "Esecuzioni concluse con errore.", "worker")
	m.items = counter("job_items_total", "Elementi elaborati dai lavori periodici.", "worker")
	m.jobDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{Namespace: "regia", Name: "job_duration_seconds", Help: "Durata dei lavori periodici.", Buckets: prometheus.ExponentialBuckets(0.01, 3, 12)}, []string{"worker"})
	m.registry.MustRegister(m.duration, m.jobDuration)
	m.attempts = counter("queue_attempts_total", "Tentativi di consegna.", "queue")
	m.failures = counter("queue_errors_total", "Tentativi di consegna falliti.", "queue")
	m.inFlight = gauge("queue_in_flight", "Consegne in corso nel processo.", "queue")
	m.waiting = gauge("pool_waiting", "Richieste in attesa di una connessione.", "pool")
	for _, queue := range []string{"email", "webhook"} {
		m.attempts.WithLabelValues(queue)
		m.failures.WithLabelValues(queue)
		m.inFlight.WithLabelValues(queue)
	}
	return m
}

// Job misura un ciclo, comprese le esecuzioni senza lavoro. Il nome è fisso
// per ogni lavoro e non contiene mai nomi di organizzazioni o configurazioni.
func Job(ctx context.Context, name string) func(int, error) {
	r := current(ctx)
	if r == nil || r.metrics == nil {
		return func(int, error) {}
	}
	m := r.metrics
	start := time.Now()
	return func(count int, err error) {
		m.jobRuns.WithLabelValues(name).Inc()
		failures := m.jobErrors.WithLabelValues(name)
		if err != nil {
			failures.Inc()
		}
		m.items.WithLabelValues(name).Add(float64(max(0, count)))
		m.jobDuration.WithLabelValues(name).Observe(time.Since(start).Seconds())
	}
}

// Delivery conta una consegna effettiva, anche quando il lavoro che la
// esegue ha rinviato il tentativo e non restituisce un errore al chiamante.
func Delivery(ctx context.Context, queue string) func(bool) {
	r := current(ctx)
	if r == nil || r.metrics == nil {
		return func(bool) {}
	}
	m := r.metrics
	m.attempts.WithLabelValues(queue).Inc()
	gauge := m.inFlight.WithLabelValues(queue)
	gauge.Inc()
	return func(failed bool) {
		gauge.Dec()
		if failed {
			m.failures.WithLabelValues(queue).Inc()
		}
	}
}

// Run mantiene il conteggio parziale anche se una parte del lavoro fallisce.
func Run[N int | int64](ctx context.Context, name string, work func(context.Context) (N, error)) (N, error) {
	finish := Job(ctx, name)
	n, err := work(ctx)
	finish(int(n), err)
	return n, err
}
