// Package httpwait lascia allungare la scadenza di scrittura di una risposta HTTP a chi, lontano dal
// gestore, sa che il lavoro durerà a lungo. Il server chiude le risposte dopo un minuto: basta alle pagine
// normali, non a una chiamata a un modello.
package httpwait

import (
	"context"
	"net/http"
	"sync"
	"time"
)

type key struct{}

type response struct {
	mu    sync.Mutex
	rc    *http.ResponseController
	until time.Time
}

// With mette nel contesto la risposta da tenere aperta. La funzione restituita va chiamata alla fine della
// richiesta: dopo, un lavoro rimasto in sottofondo non deve toccare la connessione, che serve già ad altro.
func With(ctx context.Context, w http.ResponseWriter) (context.Context, func()) {
	r := &response{rc: http.NewResponseController(w)}
	return context.WithValue(ctx, key{}, r), func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.rc = nil
	}
}

// Extend tiene aperta la risposta almeno per la durata indicata. Non accorcia quanto chiesto prima e non fa
// niente fuori da una richiesta HTTP.
func Extend(ctx context.Context, d time.Duration) {
	r, _ := ctx.Value(key{}).(*response)
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if until := time.Now().Add(d); r.rc != nil && until.After(r.until) {
		r.until = until
		_ = r.rc.SetWriteDeadline(until)
	}
}
