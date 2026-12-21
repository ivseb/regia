package ghapi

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
	cl, err := New(Options{HTTP: srv.Client(), BaseURL: srv.URL, Auth: Auth{Mode: "none"}})
	if err != nil {
		t.Fatal(err)
	}
	err = cl.request(t.Context(), http.MethodPost, "/app/installations/1/access_tokens", nil, "", nil)
	if _, limited := IsRateLimited(err); !limited || cl.Requests() != 1 {
		t.Fatalf("scritture effettuate %d, errore %v", cl.Requests(), err)
	}
}
