package queue

import (
	"context"
	"testing"
	"time"
)

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	for range 200 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("non è successo in tempo")
}

// Le persone passano davanti al lavoro in sottofondo, che non occupa mai tutti i posti.
func TestLine(t *testing.T) {
	l := &line{}
	bg, entered := Background(context.Background()), make(chan string, 10)
	leave := map[string]func(){}
	enter := func(ctx context.Context, m string) {
		free, err := l.enter(ctx, "t", m)
		if err != nil {
			entered <- "rinuncia " + m
			return
		}
		l.mu.Lock()
		leave[m] = free
		l.mu.Unlock()
		entered <- m
	}
	queued := func(n int) {
		t.Helper()
		waitUntil(t, func() bool { l.mu.Lock(); defer l.mu.Unlock(); return len(l.waiting) == n })
	}
	free := func(m string) {
		l.mu.Lock()
		f := leave[m]
		l.mu.Unlock()
		f()
	}
	want := func(m string) {
		t.Helper()
		select {
		case got := <-entered:
			if got != m {
				t.Fatalf("è entrato %q invece di %q", got, m)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("%q non è entrato", m)
		}
	}
	enter(bg, "lettura1")
	enter(bg, "lettura2")
	want("lettura1")
	want("lettura2")
	go enter(bg, "lettura3")
	queued(1)
	enter(context.Background(), "anna") // il terzo posto è per le persone
	want("anna")
	go enter(context.Background(), "bruno")
	queued(2)
	ctx, stop := context.WithCancel(context.Background())
	go enter(ctx, "carla")
	queued(3)
	if n, ok := l.ahead("t", "carla"); !ok || n != 1 {
		t.Fatalf("prima di Carla: %d %v", n, ok)
	}
	if _, ok := l.ahead("t", "lettura3"); ok {
		t.Fatal("il lavoro in sottofondo non è una persona in attesa")
	}
	if _, ok := l.ahead("altra", "carla"); ok {
		t.Fatal("un'altra organizzazione non vede la coda di questa")
	}
	stop()
	want("rinuncia carla")
	free("lettura1")
	want("bruno") // arrivato dopo la lettura, ma è una persona
	free("anna")
	want("lettura3")
	free("lettura2")
	free("lettura3")
	free("bruno")
	if l.running != 0 || l.background != 0 || len(l.waiting) != 0 {
		t.Fatalf("la coda non è vuota: %+v", l)
	}
}
