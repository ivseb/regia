//go:build devtools

package itest

import (
	"bufio"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

// listen apre il flusso degli avvisi in tempo reale (quello che le pagine aperte ascoltano) e restituisce gli
// avvisi man mano che arrivano.
func listen(t *testing.T, u *user) (<-chan string, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", u.base+"/api/v1/events", nil)
	resp, err := u.c.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		cancel()
		t.Fatalf("flusso di eventi: %v %v", err, resp)
	}
	events := make(chan string, 8)
	go func() {
		defer resp.Body.Close()
		for sc := bufio.NewScanner(resp.Body); sc.Scan(); {
			if s, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				select {
				case events <- s:
				default:
				}
			}
		}
	}()
	return events, cancel
}

// silent esegue fn e verifica che alle pagine aperte non arrivi nessun avviso: è così per le anteprime e per le
// letture fatte in POST (internal/api/shared/events.go). Se l'avviso partisse, la pagina che mostra l'anteprima si
// ricaricherebbe, la richiederebbe di nuovo e così all'infinito.
func silent(t *testing.T, u *user, what string, fn func()) {
	t.Helper()
	events, cancel := listen(t, u)
	defer cancel()
	// L'avviso di una modifica fatta subito prima può arrivare con un attimo di ritardo: non è di fn.
	time.Sleep(60 * time.Millisecond)
	for len(events) > 0 {
		<-events
	}
	fn()
	select {
	case ev := <-events:
		t.Errorf("%s: non è una modifica da annunciare alle pagine aperte, arrivato %s", what, ev)
	case <-time.After(400 * time.Millisecond):
	}
}

// announced esegue fn e verifica che l'avviso parta: la modifica vera si deve vedere nelle pagine aperte.
func announced(t *testing.T, u *user, what string, fn func()) {
	t.Helper()
	events, cancel := listen(t, u)
	defer cancel()
	fn()
	select {
	case <-events:
	case <-time.After(3 * time.Second):
		t.Errorf("%s: è una modifica, le pagine aperte vanno avvisate", what)
	}
}
