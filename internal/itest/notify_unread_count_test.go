//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// La campanella conta ciò che l'elenco mostra: le notifiche di un elemento eliminato non si contano più, perché nessuno
// potrebbe aprirle per azzerare il numero.
func TestUnreadCountLeavesOutDeletedElements(t *testing.T) {
	e := newAdminEnv(t)
	ctx := context.Background()
	id := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Da eliminare", "description": "x"}, http.StatusCreated)["id"]
	if _, err := needDB(t).Owner.Exec(ctx, `insert into notifications (tenant_id, member_id, kind, element_id)
		select e.tenant_id, m.id, 'comment', e.id from elements e join members m on m.tenant_id = e.tenant_id where e.id = $1`, id); err != nil {
		t.Fatal(err)
	}
	read := func() (unread, listed int) {
		unread = int(e.admin.do("GET", "/api/v1/notifications/count", nil, http.StatusOK)["unread"].(float64))
		return unread, len(e.admin.do("GET", "/api/v1/notifications?unread=true", nil, http.StatusOK)["items"].([]any))
	}
	before, listed := read()
	if before < 1 || before != listed {
		t.Fatalf("before deleting: %d counted, %d listed", before, listed)
	}
	if _, err := needDB(t).Owner.Exec(ctx, `update elements set deleted_at = now() where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if after, listed := read(); after != listed || after != before-1 {
		t.Errorf("after deleting: %d counted, %d listed, want %d", after, listed, before-1)
	}
}
