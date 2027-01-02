//go:build devtools

package itest

import (
	"fmt"
	"net/http"
	"testing"
)

// «Eventi precedenti» compare solo se ce ne sono: anche quando l'ultima pagina è piena giusta.
func TestAuditPageOffersOlderEventsOnlyWhenThereAreSome(t *testing.T) {
	e := newAdminEnv(t)
	for _, name := range []string{"Uno", "Due", "Tre"} {
		e.admin.do("POST", "/api/v1/teams", map[string]any{"name": name}, http.StatusCreated)
	}
	page := func(limit int) (int, any) {
		res := e.admin.do("GET", fmt.Sprintf("/api/v1/audit?limit=%d", limit), nil, http.StatusOK)
		return len(res["items"].([]any)), res["next_before"]
	}
	total, next := page(500)
	if total < 3 || next != nil {
		t.Fatalf("%d events, next_before %v", total, next)
	}
	if n, next := page(total); n != total || next != nil {
		t.Errorf("a full last page: %d events, next_before %v, want %d and none", n, next, total)
	}
	if n, next := page(total - 1); n != total-1 || next == nil {
		t.Errorf("with one event left: %d events, next_before %v", n, next)
	}
}
