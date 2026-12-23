// Package queue mette in fila le richieste a un modello che gira su un computer della rete interna: ne regge poche
// insieme. Le persone passano prima del lavoro in sottofondo. La fila è in memoria, una per istanza di Regia.
package queue

import (
	"context"
	"slices"
	"sync"
)

const (
	// atOnce sono le richieste insieme: di più rallentano tutte. Uno dei posti resta sempre libero per le persone.
	atOnce           = 3
	backgroundAtOnce = 2
)

type backgroundKey struct{}

// Background segna il lavoro che nessuno sta aspettando davanti allo schermo: in coda lascia passare le persone.
func Background(ctx context.Context) context.Context {
	return context.WithValue(ctx, backgroundKey{}, true)
}

// ticket è una richiesta in coda. ready si chiude quando tocca a lei.
type ticket struct {
	ready            chan struct{}
	tenantID, member string
	background       bool
}

// line è la coda di un fornitore della rete interna.
type line struct {
	mu                  sync.Mutex
	running, background int
	waiting             []*ticket
}

// next fa entrare chi può: prima le persone, poi il lavoro in sottofondo. Va chiamata con il blocco preso.
func (l *line) next() {
	for l.running < atOnce {
		i := slices.IndexFunc(l.waiting, func(t *ticket) bool { return !t.background })
		if i < 0 && l.background < backgroundAtOnce && len(l.waiting) > 0 {
			i = 0
		}
		if i < 0 {
			return
		}
		t := l.waiting[i]
		l.waiting = slices.Delete(l.waiting, i, i+1)
		l.running++
		if t.background {
			l.background++
		}
		close(t.ready)
	}
}

func (l *line) leave(t *ticket) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running--
	if t.background {
		l.background--
	}
	l.next()
}

// enter aspetta il proprio turno. La funzione restituita libera il posto; con un errore non c'è niente da liberare.
func (l *line) enter(ctx context.Context, tenantID, member string) (func(), error) {
	background, _ := ctx.Value(backgroundKey{}).(bool)
	t := &ticket{ready: make(chan struct{}), tenantID: tenantID, member: member, background: background}
	l.mu.Lock()
	l.waiting = append(l.waiting, t)
	l.next()
	l.mu.Unlock()
	select {
	case <-t.ready:
		return func() { l.leave(t) }, nil
	case <-ctx.Done():
	}
	l.mu.Lock()
	i := slices.Index(l.waiting, t)
	if i >= 0 {
		l.waiting = slices.Delete(l.waiting, i, i+1)
	}
	l.mu.Unlock()
	if i < 0 { // il posto è arrivato proprio mentre si rinunciava
		l.leave(t)
	}
	return nil, ctx.Err()
}

// ahead dice quante persone sono in coda prima della prima richiesta di un membro; falso se non sta aspettando.
func (l *line) ahead(tenantID, member string) (int, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	n := 0
	for _, t := range l.waiting {
		switch {
		case t.background:
		case t.tenantID == tenantID && t.member == member:
			return n, true
		default:
			n++
		}
	}
	return 0, false
}

// Lines sono le code, una per indirizzo: due organizzazioni che usano lo stesso indirizzo usano lo stesso computer.
type Lines struct{ byAddress sync.Map }

// Enter aspetta il proprio turno all'indirizzo. La funzione restituita libera il posto.
func (l *Lines) Enter(ctx context.Context, address, tenantID, member string) (func(), error) {
	v, _ := l.byAddress.LoadOrStore(address, &line{})
	return v.(*line).enter(ctx, tenantID, member)
}

// Place è il posto in coda di una persona.
type Place struct {
	Waiting bool `json:"waiting"`
	// Ahead: le persone che hanno chiesto prima.
	Ahead int `json:"ahead"`
}

// Of dice se una richiesta del membro sta aspettando, e quante persone ha davanti.
func (l *Lines) Of(tenantID, member string) Place {
	var out Place
	l.byAddress.Range(func(_, v any) bool {
		out.Ahead, out.Waiting = v.(*line).ahead(tenantID, member)
		return !out.Waiting
	})
	return out
}
