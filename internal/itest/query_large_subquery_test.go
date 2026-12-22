//go:build devtools

package itest

import (
	"net/http"
	"net/url"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"

	enginesearch "regia/internal/engine/search"
	"regia/internal/platform/db"
)

// Sottoquery che trovano più di SubqueryMaxIDs elementi (2000): non si fermano più con
// un errore ma entrano nella query come SQL annidato. I risultati sono gli stessi con gli id
// (tetto alto), con la scelta automatica (2000) e con la sottoquery sempre annidata (0), anche
// negati, annidati e sul genitore; un richiedente del portale (senza element.read) non scopre,
// attraverso la sottoquery annidata, elementi o collegamenti che non vede.
func TestQueryLargeSubquery(t *testing.T) {
	e := newOndata2(t, "qbig")
	newReq := func(u *user, title string) (string, string) {
		r := u.do("POST", "/api/v1/demand/requests", map[string]any{"title": title, "description": "Richiesta per le sottoquery grandi."}, http.StatusCreated)
		return r["key"].(string), r["id"].(string)
	}
	pKey, pID := newReq(e.cur, "Padre visibile")
	hKey, hID := newReq(e.cur, "Bersaglio nascosto")
	xKey, xID := newReq(e.admin, "Estraneo figlio")
	yKey, yID := newReq(e.cur, "Figlio curioso")
	zKey, _ := newReq(e.admin, "Solitario")

	// 2.100 richieste «Massa visibile» del richiedente, figlie di P e che dipendono da P, e 30
	// «Massa riservata» dell'amministratore, figlie di H e che dipendono da H: il richiedente
	// vede le prime (sono sue) e non le seconde. X (dell'amministratore) è figlia di una massa
	// visibile, Y (del richiedente) di una riservata.
	const visibleOnes, confidentialF = 2100, 30
	if err := e.d.InTenant(e.ctx, e.tid, db.TenantOpts{}, func(tx pgx.Tx) error {
		ins := `insert into elements (tenant_id, id, space_id, type_id, number, title, state_id, reporter_id, parent_id, created_by, updated_by)
			select app_tenant(), gen_random_uuid(), t.space_id, t.type_id,
			       (select max(number) from elements where space_id = t.space_id) + g, $2 || ' ' || g, t.state_id, $3::uuid, $1::uuid, $3::uuid, $3::uuid
			from elements t, generate_series(1, $4::int) g where t.id = $1::uuid`
		if _, err := tx.Exec(e.ctx, ins, pID, "Massa visibile", e.cur.member, visibleOnes); err != nil {
			return err
		}
		if _, err := tx.Exec(e.ctx, ins, hID, "Massa riservata", e.admin.member, confidentialF); err != nil {
			return err
		}
		if _, err := tx.Exec(e.ctx, `update spaces s set next_number = (select max(number) + 1 from elements where space_id = s.id)
			where id = (select space_id from elements where id = $1)`, pID); err != nil {
			return err
		}
		if _, err := tx.Exec(e.ctx, `insert into relations (tenant_id, id, type_id, source_id, target_id)
			select app_tenant(), gen_random_uuid(), (select id from relation_types where key = 'depends_on'), id, parent_id
			from elements where parent_id = any($1::uuid[])`, []string{pID, hID}); err != nil {
			return err
		}
		if _, err := tx.Exec(e.ctx, `update elements set parent_id = (select id from elements where parent_id = $2 and title like 'Massa visibile%' limit 1) where id = $1`, xID, pID); err != nil {
			return err
		}
		_, err := tx.Exec(e.ctx, `update elements set parent_id = (select id from elements where parent_id = $2 limit 1) where id = $1`, yID, hID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// Le statistiche del planner, come le aggiorna l'autovacuum dopo un caricamento: senza, su
	// tabelle mai analizzate Postgres stima una riga e sceglie join annidati quadratici (5 s).
	if _, err := e.d.Owner.Exec(e.ctx, "analyze elements; analyze relations"); err != nil {
		t.Fatal(err)
	}

	// Tutte le pagine della query, con il cursore.
	all := func(u *user, q string) []string {
		t.Helper()
		var out []string
		path := "/api/v1/elements?limit=200&q=" + url.QueryEscape(q)
		for range 30 {
			res := u.do("GET", path, nil, http.StatusOK)
			for _, it := range e.list(res["items"]) {
				out = append(out, e.obj(it)["key"].(string))
			}
			next, _ := res["next"].(string)
			if next == "" {
				slices.Sort(out)
				return out
			}
			path = "/api/v1/elements?limit=200&q=" + url.QueryEscape(q) + "&cursor=" + url.QueryEscape(next)
		}
		t.Fatalf("%q: troppe pagine", q)
		return nil
	}
	set := func(keys ...string) []string { out := append([]string{}, keys...); slices.Sort(out); return out }
	cases := []struct {
		u     *user
		chi   string
		q     string
		want  []string
		count int // per i risultati grandi: solo quanti sono
	}{
		// Chi vede tutto.
		{u: e.ed, chi: "editor", q: `collegata: (massa)`, want: set(pKey, hKey)},
		{u: e.ed, chi: "editor", q: `"è prerequisito di": (tipo: business_request massa)`, want: set(pKey, hKey)},
		{u: e.ed, chi: "editor", q: `genitore: (massa)`, want: set(xKey, yKey)},
		{u: e.ed, chi: "editor", q: `tipo: business_request -collegata: (massa) -genitore: presente`, want: set(zKey)},
		{u: e.ed, chi: "editor", q: `collegata: (genitore: ` + pKey + `, ` + hKey + `)`, want: set(pKey, hKey)},
		{u: e.ed, chi: "editor", q: `collegata: (collegata: (massa))`, count: visibleOnes + confidentialF},
		// Il richiedente: la sottoquery trova solo le 2.100 masse sue (sempre oltre il tetto),
		// e i collegamenti verso le masse riservate non contano.
		{u: e.cur, chi: "richiedente", q: `collegata: (massa)`, want: set(pKey)},
		{u: e.cur, chi: "richiedente", q: `"è prerequisito di": (tipo: business_request massa)`, want: set(pKey)},
		{u: e.cur, chi: "richiedente", q: `genitore: (massa)`, want: set()},
		{u: e.cur, chi: "richiedente", q: `tipo: business_request -collegata: (massa) -genitore: presente`, want: set(hKey)},
		{u: e.cur, chi: "richiedente", q: `collegata: (genitore: ` + pKey + `, ` + hKey + `)`, want: set(pKey)},
		{u: e.cur, chi: "richiedente", q: `collegata: (collegata: (massa))`, count: visibleOnes},
	}
	old := enginesearch.SubqueryMaxIDs
	defer func() { enginesearch.SubqueryMaxIDs = old }()
	for _, strat := range []int{1 << 30, 2000, 0} { // tutti id; scelta automatica; sempre annidata
		enginesearch.SubqueryMaxIDs = strat
		for _, c := range cases {
			got := all(c.u, c.q)
			if got == nil {
				got = []string{}
			}
			if c.want != nil && !slices.Equal(got, c.want) {
				t.Errorf("[tetto %d, %s] %s: %v, attesi %v", strat, c.chi, c.q, got, c.want)
			}
			if c.want == nil && len(got) != c.count {
				t.Errorf("[tetto %d, %s] %s: %d risultati, attesi %d", strat, c.chi, c.q, len(got), c.count)
			}
		}
	}
}
