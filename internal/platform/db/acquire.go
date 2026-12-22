package db

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/multitracer"
	"github.com/jackc/pgx/v5/pgxpool"
)

// pgxpool.Acquire è il punto comune anche a Query, Exec, BeginTx e Ping. Solo qui si
// applica il limite di attesa: una volta ottenuta la connessione vale la scadenza originale.
func limitAcquisition(cfg *pgxpool.Config, timeout time.Duration) {
	var t *multitracer.Tracer
	if existing := cfg.ConnConfig.Tracer; existing != nil {
		t = multitracer.New(existing)
	} else {
		t = multitracer.New()
	}
	t.PoolAcquireTracers = append(t.PoolAcquireTracers, acquireLimit(timeout))
	cfg.ConnConfig.Tracer = t
}

type acquireLimit time.Duration
type cancelKey struct{}
type trackingKey struct{}

var errAcquireTimeout = errors.New("tempo di acquisizione della connessione esaurito")

// TraceAcquireStart fissa il tempo massimo di attesa di una connessione libera: scaduto, l'acquisizione fallisce con errAcquireTimeout.
func (a acquireLimit) TraceAcquireStart(ctx context.Context, _ *pgxpool.Pool, _ pgxpool.TraceAcquireStartData) context.Context {
	wait, cancel := context.WithTimeoutCause(ctx, time.Duration(a), errAcquireTimeout)
	return context.WithValue(wait, cancelKey{}, cancel)
}

// TraceAcquireEnd libera il timer dell'attesa e, se la connessione non è arrivata entro il limite, segna la richiesta come scaduta per attesa e non per altre cause.
func (acquireLimit) TraceAcquireEnd(ctx context.Context, _ *pgxpool.Pool, data pgxpool.TraceAcquireEndData) {
	cancel := ctx.Value(cancelKey{}).(context.CancelFunc)
	cancel()
	if data.Err != nil && context.Cause(ctx) == errAcquireTimeout {
		if flag, ok := ctx.Value(trackingKey{}).(*atomic.Bool); ok {
			flag.Store(true)
		}
	}
}

// TrackAcquisition non alloca lo stato per richiesta se il limite è spento.
func (d *DB) TrackAcquisition(ctx context.Context) context.Context {
	if d != nil && d.limitAcquisitions {
		return WithAcquireTracking(ctx)
	}
	return ctx
}

// WithAcquireTracking isola le attese di una richiesta, anche se usa più goroutine.
func WithAcquireTracking(ctx context.Context) context.Context {
	return context.WithValue(ctx, trackingKey{}, new(atomic.Bool))
}

// AcquireTimedOut distingue la saturazione del pool dalla scadenza del chiamante.
// pgxpool restituisce context.DeadlineExceeded in entrambi i casi.
func AcquireTimedOut(ctx context.Context) bool {
	flag, ok := ctx.Value(trackingKey{}).(*atomic.Bool)
	return ok && flag.Load()
}
