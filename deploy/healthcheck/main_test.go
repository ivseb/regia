package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLocalHealth(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusFound, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/healthz" || r.Method != http.MethodGet {
					t.Errorf("richiesta inattesa: %s %s", r.Method, r.URL.Path)
					return
				}
				w.Header().Set("Location", "/other")
				w.WriteHeader(status)
			}))
			defer server.Close()
			if healthy(server.URL) != (status == http.StatusOK) {
				t.Errorf("esito inatteso per HTTP %d", status)
			}
		})
	}
}
