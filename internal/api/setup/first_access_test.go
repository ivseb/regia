package setup

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"regia/internal/api/shared"
)

func TestFirstAccessRequiresValidCode(t *testing.T) {
	for _, credential := range []*shared.InitialSetup{nil, {}} {
		s := &Server{State: &shared.State{Setup: credential}}
		r := httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"code":"expired"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		s.initialSetup(w, r)
		var problem shared.Problem
		if err := json.Unmarshal(w.Body.Bytes(), &problem); err != nil || w.Code != http.StatusForbidden || problem.Code != "auth.setup_denied" {
			t.Fatalf("accesso iniziale senza codice valido: %d %q, %v", w.Code, problem.Code, err)
		}
	}
}
