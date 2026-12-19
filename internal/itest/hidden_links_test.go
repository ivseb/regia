//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
)

// Un collegamento verso una story che non si può vedere compare solo come numero, senza chiave né titolo;
// chi vede entrambe le story vede il collegamento.
func TestHiddenLinkedObject(t *testing.T) {
	e, _, claims, _, key, mario, laura := reorgSetup(t)
	ctx := context.Background()
	_, other := teamStory(t, e, "Liquidazioni", claims, "Perizia online")
	ids := map[string]string{}
	for _, k := range []string{key, other} {
		ids[k] = e.admin.do("GET", "/api/v1/elements/"+k, nil, http.StatusOK)["element"].(map[string]any)["id"].(string)
	}
	if _, err := testDB.Owner.Exec(ctx, `insert into relation_types (tenant_id, key, outward_name, inward_name) values ($1, 'relates_test', 'collegata a', 'collegata da')`, e.tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Owner.Exec(ctx, `insert into relations (tenant_id, type_id, source_id, target_id)
		select $1, id, $2, $3 from relation_types where tenant_id = $1 and key = 'relates_test'`, e.tenantID, ids[other], ids[key]); err != nil {
		t.Fatal(err)
	}
	links := laura.doRaw("GET", "/api/v1/elements/"+other+"/links", nil).body
	if strings.Contains(links, key) || strings.Contains(links, "Pagamento con il telefono") || !strings.Contains(links, `"hidden":1`) {
		t.Fatalf("Laura deve vedere solo che c'è un oggetto non visibile: %s", links)
	}
	if l := e.admin.doRaw("GET", "/api/v1/elements/"+other+"/links", nil).body; !strings.Contains(l, key) || !strings.Contains(l, `"hidden":0`) {
		t.Fatalf("chi vede tutto vede il collegamento: %s", l)
	}
	_ = mario
}
