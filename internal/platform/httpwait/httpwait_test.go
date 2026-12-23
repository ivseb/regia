package httpwait

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestExtendKeepsTheResponseOpen(t *testing.T) {
	var left context.Context
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, done := With(r.Context(), w)
		defer done()
		left = ctx
		if r.URL.Path == "/long" {
			Extend(ctx, 5*time.Second)
			Extend(ctx, time.Millisecond) // non accorcia
		}
		time.Sleep(250 * time.Millisecond)
		_, _ = io.WriteString(w, "fatto")
	}))
	srv.Config.WriteTimeout = 100 * time.Millisecond
	srv.Start()
	defer srv.Close()
	get := func(path string) string {
		res, err := http.Get(srv.URL + path)
		if err != nil {
			return ""
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	if got := get("/short"); got != "" {
		t.Fatalf("senza prolungare la risposta doveva chiudersi: %q", got)
	}
	if got := get("/long"); got != "fatto" {
		t.Fatalf("risposta persa: %q", got)
	}
	Extend(left, time.Second) // a richiesta finita non fa niente
	Extend(context.Background(), time.Second)
}
