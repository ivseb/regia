package itest

import (
	"context"
	"net/http"
	"os"
	"strings"
	"testing"
)

// F72 (simulazione Voltaria): «Pronto» di un caso di test vuol dire «pronto per essere eseguito»: non è una fase
// finale, il caso resta modificabile e non porta «Chiusa il». «Obsoleto» invece chiude. La migrazione 0275
// corregge le organizzazioni che avevano «Pronto» come fase finale.
func TestCasoDiTestProntoNonEChiuso(t *testing.T) {
	e := newTMEnv(t, "pronto")
	qa := e.qa
	const base = "/api/v1/testing"
	e.admin.do("POST", base+"/setup", nil, http.StatusOK)
	c := qa.do("POST", base+"/cases", map[string]any{"space": "WEB", "title": "Bonifico",
		"steps": []any{map[string]any{"action": "Apri", "expected": "Si apre"}}}, http.StatusCreated)
	id := c["id"].(string)
	state := func() map[string]any {
		return qa.do("GET", "/api/v1/elements/"+id, nil, http.StatusOK)["element"].(map[string]any)
	}
	qa.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Pronto"}, http.StatusOK)
	check := func(when string) {
		t.Helper()
		el := state()
		if el["state"] != "Pronto" || el["state_category"] != "in_progress" || el["resolved_at"] != nil {
			t.Fatalf("%s: «Pronto» non deve essere una fase finale: %v / %v / %v", when, el["state"], el["state_category"], el["resolved_at"])
		}
		qa.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": el["version"], "title": "Bonifico (" + when + ")"}, http.StatusOK)
	}
	check("nuovo")

	// Un'organizzazione creata prima della correzione: «Pronto» finale, caso chiuso, definizione pubblicata con «done».
	ctx := context.Background()
	for _, q := range []string{
		`update options set category = 'done' where lower(name) = 'pronto' and tenant_id = (select id from tenants where slug = $1)`,
		`update elements set resolved_at = now() where id = $2 and tenant_id = (select id from tenants where slug = $1)`,
		`alter table process_versions disable trigger process_versions_immutable`,
		`update process_versions set definition = replace(definition::text, '"category": "in_progress", "color": "#3A7A1C"', '"category": "done", "color": "#3A7A1C"')::jsonb
		   where definition::text like '%#3A7A1C%' and tenant_id = (select id from tenants where slug = $1)`,
		`alter table process_versions enable trigger process_versions_immutable`,
	} {
		var args []any
		switch {
		case strings.Contains(q, "$2"):
			args = []any{e.slug, id}
		case strings.Contains(q, "$1"):
			args = []any{e.slug}
		}
		if _, err := testDB.Owner.Exec(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	qa.do("PATCH", "/api/v1/elements/"+id, map[string]any{"version": state()["version"], "title": "x"}, http.StatusUnprocessableEntity)
	sql, err := os.ReadFile("../../migrations/0275_caso_di_test_pronto_non_chiuso.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Owner.Exec(ctx, string(sql)); err != nil {
		t.Fatalf("migrazione 0275: %v", err)
	}
	check("dopo la migrazione")
	var done int
	if err := testDB.Owner.QueryRow(ctx, `select count(*) from process_versions where definition @> '{"phases": [{"name": "Pronto", "category": "done"}]}'
		and tenant_id = (select id from tenants where slug = $1)`, e.slug).Scan(&done); err != nil || done != 0 {
		t.Fatalf("la definizione pubblicata ha ancora «Pronto» finale: %d %v", done, err)
	}
}
