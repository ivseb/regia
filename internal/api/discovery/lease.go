package discovery

import (
	"context"
	"time"
)

// leaseBeat è ogni quanto si rinnova una prenotazione, che dura 90 secondi: due rinnovi mancati non la fanno scadere.
const leaseBeat = 25 * time.Second

// keepLease rinnova la prenotazione di un lavoro lungo finché non si chiama la funzione restituita. La prenotazione è
// breve perché un riavvio del servizio interrompe il lavoro: così un altro giro lo riprende dopo poco.
func (s *Server) keepLease(ctx context.Context, renew func(context.Context) error) (stop func()) {
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		t := time.NewTicker(leaseBeat)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				if err := renew(ctx); err != nil && ctx.Err() == nil {
					s.Log.Warn("rinnovo di un lavoro delle Discovery", "error", err)
				}
			}
		}
	}()
	return cancel
}
