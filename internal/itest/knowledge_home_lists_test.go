//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"
)

// I numeri in alto nella pagina «Documenti» si aprono sui loro elenchi: devono contenere ciò che i numeri contano. E una
// ricerca che trova più pagine di quante ne mostra lo dice.
func TestKnowledgeHomeListsHoldWhatTheNumbersCount(t *testing.T) {
	e := newTodoEnv(t)
	admin := e.users["admin"]
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	page := admin.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Procedura di ripristino"}, http.StatusCreated)["page"].(map[string]any)
	const copies = 59
	if _, err := needDB(t).Owner.Exec(context.Background(), `with n as (select i, gen_random_uuid() as id from generate_series(1, $2::int) i),
		el as (insert into elements select (jsonb_populate_record(x, jsonb_build_object('id', n.id, 'number', x.number + n.i, 'ref', x.ref || '-' || n.i))).*
			from elements x, n where x.id = $1 returning id, tenant_id)
		insert into kb_pages (tenant_id, element_id, controlled, next_review) select tenant_id, id, true, current_date - 3 from el`, page["id"], copies); err != nil {
		t.Fatal(err)
	}
	home := admin.do("GET", "/api/v1/kb/home", nil, http.StatusOK)
	overdue := int(home["indicators"].(map[string]any)["review_overdue"].(float64))
	if listed := len(home["review_due"].([]any)); overdue != copies || listed != overdue {
		t.Errorf("%d overdue reviews counted, %d listed, want %d", overdue, listed, copies)
	}
	found := admin.do("GET", "/api/v1/kb/spaces/DOC/search?q=ripristino", nil, http.StatusOK)
	if n := len(found["items"].([]any)); n != 50 || found["more"] != true {
		t.Errorf("a search with %d matches: %d shown, more %v", copies+1, n, found["more"])
	}
	if none := admin.do("GET", "/api/v1/kb/spaces/DOC/search?q=introvabile", nil, http.StatusOK); len(none["items"].([]any)) != 0 || none["more"] != false {
		t.Errorf("a search with no match: %v", none)
	}
}
