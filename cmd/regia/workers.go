package main

import (
	"context"
	"log/slog"
	"time"

	"regia/internal/platform/db"
)

type workers struct {
	ctx     context.Context
	db      *db.DB
	log     *slog.Logger
	enabled bool
}

// Alcuni cicli lavorano subito e scelgono un intervallo predefinito se ricevono
// zero. Per disattivarli occorre quindi evitare di creare la goroutine.
func (w workers) start(interval time.Duration, run func(context.Context, time.Duration)) bool {
	if !w.enabled || interval <= 0 {
		return false
	}
	go run(w.ctx, interval)
	return true
}

func (w workers) withLog(interval time.Duration, run func(context.Context, time.Duration, *slog.Logger)) {
	w.start(interval, func(ctx context.Context, d time.Duration) { run(ctx, d, w.log) })
}

func (w workers) withDB(interval time.Duration, run func(context.Context, *db.DB, time.Duration, *slog.Logger)) {
	w.start(interval, func(ctx context.Context, d time.Duration) { run(ctx, w.db, d, w.log) })
}
