package giteaapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNoWriteRetryAfterRateLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	cl, err := New(Options{HTTP: srv.Client(), BaseURL: srv.URL, Token: "test"})
	if err != nil {
		t.Fatal(err)
	}
	err = cl.DispatchWorkflow(t.Context(), "example/project", "task.yml", "main", nil)
	if _, limited := IsRateLimited(err); !limited || cl.Requests() != 1 {
		t.Fatalf("scritture effettuate %d, errore %v", cl.Requests(), err)
	}
}
