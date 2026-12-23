package openaicompat

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"regia/internal/ai"
)

const goodAnswer = `{"model":"m","choices":[{"finish_reason":"stop","message":{"role":"assistant","content":"ok"}}]}`

// Il ragionamento scelto arriva al servizio; in automatico si chiede solo di ragionare poco dove basta. Un servizio
// che non lo conosce riceve la richiesta senza, e da lì in poi non gliela si manda più.
func TestReasoningEffort(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in wireRequest
		_ = json.NewDecoder(r.Body).Decode(&in)
		got = append(got, in.Model+":"+in.ReasoningEffort)
		if in.Model == "vecchio" && in.ReasoningEffort != "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"detail":[{"type":"extra_forbidden","loc":["body","reasoning_effort"]}]}`)
			return
		}
		_, _ = io.WriteString(w, goodAnswer)
	}))
	defer srv.Close()
	ask := func(req ai.Request, stream bool) {
		t.Helper()
		p, err := New(ai.ProviderConfig{BaseURL: srv.URL})
		if err != nil {
			t.Fatal(err)
		}
		if stream {
			_, err = p.(ai.Streamer).ChatStream(context.Background(), req, func(string) {})
		} else {
			_, err = p.Chat(context.Background(), req)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	ask(ai.Request{Model: "nuovo", Effort: ai.EffortHigh, EffortChosen: true}, false)
	ask(ai.Request{Model: "nuovo", Effort: ai.EffortMedium}, true)
	ask(ai.Request{Model: "nuovo", Effort: ai.EffortLow}, false)
	ask(ai.Request{Model: "vecchio", Effort: ai.EffortLow}, true)
	ask(ai.Request{Model: "vecchio", Effort: ai.EffortHigh, EffortChosen: true}, false)
	if want := []string{"nuovo:high", "nuovo:", "nuovo:low", "vecchio:low", "vecchio:", "vecchio:"}; !slices.Equal(got, want) {
		t.Fatalf("richieste %v, volute %v", got, want)
	}
}

// Un computer spento e una risposta lenta scadono entrambi: solo il primo vuol dire che il servizio non c'è.
func TestServiceDown(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-release }))
	call := func(url string, hc *http.Client) error {
		p, err := New(ai.ProviderConfig{BaseURL: url, HTTPClient: hc})
		if err != nil {
			t.Fatal(err)
		}
		_, err = p.Chat(context.Background(), ai.Request{Model: "m"})
		return err
	}
	if err := call(srv.URL, &http.Client{Timeout: 50 * time.Millisecond}); ai.Down(err) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("risposta lenta: %v", err)
	}
	close(release)
	srv.Close()
	if err := call(srv.URL, &http.Client{Timeout: time.Second}); !ai.Down(err) {
		t.Fatalf("servizio spento: %v", err)
	}
}

// La temperatura si manda solo a un modello della rete interna: alcuni servizi esterni la rifiutano.
func TestTemperature(t *testing.T) {
	for host, want := range map[string]bool{"http://10.0.0.5:8000": true, "http://localhost:1234": true, "https://api.example.com": false} {
		p, err := New(ai.ProviderConfig{BaseURL: host})
		if err != nil {
			t.Fatal(err)
		}
		if got := p.(*provider).temperature != nil; got != want {
			t.Errorf("%s: temperatura %v, voluta %v", host, got, want)
		}
	}
}
