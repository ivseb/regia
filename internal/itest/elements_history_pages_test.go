//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"testing"
)

// La storia di un elemento parte dagli eventi più recenti, in ordine dal più vecchio; con «previous» si torna indietro
// fino al primo, senza salti e senza doppioni.
func TestElementHistoryStartsFromTheLatestEvents(t *testing.T) {
	e := newAdminEnv(t)
	id := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Storia lunga", "description": "x"}, http.StatusCreated)["id"].(string)
	if _, err := needDB(t).Owner.Exec(context.Background(), `insert into activities (tenant_id, element_id, kind, field_key, added)
		select el.tenant_id, el.id, 'field', 'n', to_jsonb(g) from elements el, generate_series(1, 450) g where el.id = $1 order by g`, id); err != nil {
		t.Fatal(err)
	}
	read := func(query string) (ids []int64, previous any) {
		res := e.admin.do("GET", "/api/v1/elements/"+id+"/activity"+query, nil, http.StatusOK)
		for _, it := range res["items"].([]any) {
			ids = append(ids, int64(it.(map[string]any)["id"].(float64)))
		}
		for i := 1; i < len(ids); i++ {
			if ids[i] <= ids[i-1] {
				t.Fatalf("%q: events out of order at %d", query, i)
			}
		}
		return ids, res["previous"]
	}
	var last int64
	var total int
	if err := needDB(t).Owner.QueryRow(context.Background(), `select max(id), count(*) from activities where element_id = $1`, id).Scan(&last, &total); err != nil {
		t.Fatal(err)
	}
	page, previous := read("")
	if len(page) != 200 || page[199] != last {
		t.Fatalf("first page: %d events, the last one is %d, want 200 up to %d", len(page), page[len(page)-1], last)
	}
	seen := len(page)
	for previous != nil {
		first := page[0]
		page, previous = read(fmt.Sprintf("?before=%d", int64(previous.(float64))))
		if len(page) == 0 || page[len(page)-1] >= first {
			t.Fatalf("the page before %d does not come before it", first)
		}
		seen += len(page)
	}
	if seen != total {
		t.Errorf("walking back shows %d events, the element has %d", seen, total)
	}
	// Chi chiede le voci dopo una già letta riceve le prime che la seguono.
	if after, more := read(fmt.Sprintf("?after=%d", page[0])); len(after) != 200 || after[0] != page[1] || more != nil {
		t.Errorf("after %d: %d events from %d, want 200 from %d", page[0], len(after), after[0], page[1])
	}
}
