package shared

import (
	"net/http"
	"testing"

	"regia/internal/platform/auth"
)

// Una persona esterna che legge soltanto può fare la domanda al gate, che arriva in POST, e nessun'altra richiesta che scrive.
func TestExternalReadsAsksTheGateButDoesNotWrite(t *testing.T) {
	reviewer := &auth.Principal{Permissions: []string{"devsecops.read"}}
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{http.MethodGet, "/api/v1/devsecops/releases", true},
		{http.MethodPost, "/api/v1/devsecops/gate/release", true},
		{http.MethodPost, "/api/v1/devsecops/gate", false},
		{http.MethodPost, "/api/v1/devsecops/gate/release/altro", false},
		{http.MethodPut, "/api/v1/devsecops/gate/release", false},
	} {
		if got := externalReads(reviewer, c.method, c.path); got != c.want {
			t.Errorf("%s %s: %v", c.method, c.path, got)
		}
	}
	if externalReads(&auth.Principal{}, http.MethodPost, "/api/v1/devsecops/gate/release") {
		t.Error("senza permessi non si legge")
	}
}
