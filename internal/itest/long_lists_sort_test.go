//go:build devtools

package itest

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"regia/internal/platform/db"
)

// pagesOf legge un elenco a pagine da size righe e restituisce name di ogni riga, nell'ordine in cui arrivano.
func pagesOf(u *user, path, items string, size int, name string) []string {
	u.t.Helper()
	out := []string{}
	for offset := 0; ; offset += size {
		page := u.do("GET", fmt.Sprintf("%s&limit=%d&offset=%d", path, size, offset), nil, http.StatusOK)
		rows := cList(page[items])
		for _, r := range rows {
			out = append(out, str(cObj(r)[name]))
		}
		if len(rows) < size {
			if page["total"] != float64(len(out)) {
				u.t.Errorf("%s: total %v, righe lette %d", path, page["total"], len(out))
			}
			return out
		}
	}
}

func wantOrder(t *testing.T, label string, got []string, want string) {
	t.Helper()
	if s := strings.Join(got, " "); s != want {
		t.Errorf("%s: %q, atteso %q", label, s, want)
	}
}

// I conti di un'applicazione si cercano, si filtrano per segnale e si ordinano sul server, una pagina alla volta.
func TestApplicationAccountsSearchSortAndPages(t *testing.T) {
	e := newAccEnv(t)
	esterno := e.createMember("esterno")
	e.admin.do("POST", "/api/v1/admin/members/"+esterno.member+"/suspend", nil, http.StatusNoContent)
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome\nPAY;Pagamenti online\n"}, http.StatusOK)
	app := str(cObj(cList(e.admin.do("GET", "/api/v1/access/applications", nil, http.StatusOK)["items"])[0])["key"])
	base := "/api/v1/access/applications/" + app + "/accounts"
	uploadCSV(e.admin, base, "utente;email;nome;ruoli;privilegiato;ultimo_accesso\n"+
		"u1;uno@altrove.test;Dora;operatore;sì;2026-03-01\n"+
		"u2;due@altrove.test;Bruno;lettore;;\n"+
		"u3;"+e.email("esterno")+";Carla;lettore;;2026-01-01\n"+
		"u4;quattro@altrove.test;Aldo;contabile;;2026-02-01\n"+
		"u5;cinque@altrove.test;Elio;contabile;;\n", "", http.StatusOK)
	for query, want := range map[string]string{
		"":                            "u4 u2 u3 u1 u5",
		"sort=-name":                  "u5 u1 u3 u2 u4",
		"sort=last_login":             "u3 u4 u1 u2 u5",
		"sort=-last_login":            "u1 u4 u3 u2 u5",
		"q=contabile":                 "u4 u5",
		"q=ALTROVE&sort=-name":        "u5 u1 u2 u4",
		"signal=privileged":           "u1",
		"signal=suspended":            "u3",
		"signal=unmatched":            "u4 u2 u1 u5",
		"signal=requested":            "",
		"signal=unmatched&q=elio":     "u5",
		"status=removed":              "",
		"status=removed&sort=removed": "",
	} {
		for _, size := range []int{2, 50} {
			wantOrder(t, fmt.Sprintf("%s (%d)", query, size), pagesOf(e.admin, base+"?"+query, "accounts", size, "account"), want)
		}
	}
	if v := e.admin.do("GET", base+"?limit=2&offset=40", nil, http.StatusOK); len(cList(v["accounts"])) != 0 || v["total"] != 5.0 {
		t.Errorf("oltre la fine: %v conti su %v", v["accounts"], v["total"])
	}
	if v := e.admin.do("GET", base, nil, http.StatusOK); len(cList(v["accounts"])) != 5 {
		t.Errorf("senza limit arrivano tutti i conti: %v", v["accounts"])
	}
	e.admin.do("GET", base+"?sort=email", nil, http.StatusUnprocessableEntity)
	e.admin.do("GET", base+"?signal=boh", nil, http.StatusUnprocessableEntity)
}

// Le persone si ordinano sul server: l'elenco si ferma a mille e chi manca non si vedrebbe.
func TestPeopleSort(t *testing.T) {
	e := newAdminEnv(t)
	ctx := context.Background()
	exec := func(sql string, arg ...any) {
		t.Helper()
		if _, err := needDB(t).Owner.Exec(ctx, sql, arg...); err != nil {
			t.Fatal(err)
		}
	}
	unit := func(name string) string {
		return str(e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": name, "kind": "division"}, http.StatusCreated)["id"])
	}
	legal, sales := unit("Affari legali"), unit("Vendite")
	for _, p := range []struct{ name, unit, login string }{{"a", sales, "2026-02-01"}, {"b", "", ""}, {"c", legal, "2026-01-01"}} {
		id := str(e.admin.do("POST", "/api/v1/admin/members", map[string]any{"email": e.email("ord" + p.name), "display_name": "Ordinata " + p.name, "mode": "create"}, http.StatusCreated)["member_id"])
		exec(`delete from unit_members where member_id = $1`, id)
		if p.unit != "" {
			exec(`insert into unit_members (tenant_id, unit_id, member_id) select tenant_id, $1, id from members where id = $2`, p.unit, id)
		}
		if p.login != "" {
			exec(`update accounts set last_login_at = $1::date where id = (select account_id from members where id = $2)`, p.login, id)
		}
	}
	for sort, want := range map[string]string{"": "a b c", "name": "a b c", "-name": "c b a", "unit": "c a b", "-unit": "a c b", "last_login": "c a b", "-last_login": "a c b"} {
		got := []string{}
		for _, m := range cList(e.admin.do("GET", "/api/v1/admin/members?q=Ordinata&sort="+sort, nil, http.StatusOK)["items"]) {
			got = append(got, strings.TrimPrefix(str(cObj(m)["display_name"]), "Ordinata "))
		}
		wantOrder(t, "persone per "+sort, got, want)
	}
	e.admin.do("GET", "/api/v1/admin/members?sort=email", nil, http.StatusUnprocessableEntity)
}

// L'elenco dei rilasci si ordina per le colonne che la pagina offre, pianificati compresi.
func TestReleasesSort(t *testing.T) {
	e := newAvantiEnv(t, "rlsort")
	e.release("prod", "1.0.0", "")
	e.release("coll", "2.0.0", "")
	e.release("prod", "3.0.0", "")
	if _, err := e.d.Owner.Exec(context.Background(), `update releases set released_at = case version when '1.0.0' then '2026-03-01'::timestamptz when '2.0.0' then '2026-01-01' else '2026-05-01' end
		where tenant_id = $1`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := e.d.Owner.Exec(context.Background(), `insert into release_plans (tenant_id, id, version, service_id, application_id, environment, status, planned_for, created_at, updated_at)
		select tenant_id, gen_random_uuid(), v.version, id, application_element_id, 'prod', 'planned', v.day, now(), now()
		from services, (values ('4.0.0', '2026-02-01'::date), ('5.0.0', null)) v(version, day) where tenant_id = $1 and name = 'polizze-core'`, e.ten.TenantID); err != nil {
		t.Fatal(err)
	}
	for sort, want := range map[string]string{
		"date":  "2.0.0 4.0.0 1.0.0 3.0.0 5.0.0",
		"-date": "3.0.0 1.0.0 4.0.0 2.0.0 5.0.0",
	} {
		wantOrder(t, "rilasci per "+sort, pagesOf(e.rm, "/api/v1/devsecops/releases?sort="+sort, "items", 2, "version"), want)
	}
	rank := []string{"planned", "published", "released", "production", "cancelled"}
	for _, sort := range []string{"status", "-status", "application", "-application", "manual", "-manual", ""} {
		rows := pagesOf(e.rm, "/api/v1/devsecops/releases?sort="+sort, "items", 2, "version")
		seen := slices.Clone(rows)
		slices.Sort(seen)
		wantOrder(t, "righe per "+sort, seen, "1.0.0 2.0.0 3.0.0 4.0.0 5.0.0")
		if !strings.HasSuffix(sort, "status") {
			continue
		}
		states := []int{}
		for _, s := range pagesOf(e.rm, "/api/v1/devsecops/releases?sort="+sort, "items", 2, "status") {
			states = append(states, slices.Index(rank, s))
		}
		if sort == "-status" {
			slices.Reverse(states)
		}
		if !slices.IsSorted(states) || states[0] == states[len(states)-1] {
			t.Errorf("rilasci per %s: %v", sort, states)
		}
	}
	e.rm.do("GET", "/api/v1/devsecops/releases?sort=version", nil, http.StatusUnprocessableEntity)
}

// checkRiskPhaseOrder controlla che le fasi del registro arrivino nell'ordine del processo: il rischio più alto, che
// apre l'elenco, si porta nell'ultima fase.
func checkRiskPhaseOrder(t *testing.T, d *db.DB, tenantID string, u *user) {
	t.Helper()
	if _, err := d.Owner.Exec(context.Background(), `update elements e set state_id = (select o.id from options o join options now on now.id = e.state_id and o.option_set_id = now.option_set_id order by o.ordinal desc limit 1)
		where e.tenant_id = $1 and e.id = (select element_id from ext_risk where tenant_id = $1 order by coalesce(residual_score, inherent_score, 0) desc limit 1)`, tenantID); err != nil {
		t.Fatal(err)
	}
	want := []string{}
	rows, err := d.Owner.Query(context.Background(), `select o.name from options o where o.id in (select e.state_id from ext_risk x join elements e on e.id = x.element_id where x.tenant_id = $1) order by o.ordinal`, tenantID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		want = append(want, n)
	}
	got := []string{}
	for _, p := range cList(u.do("GET", "/api/v1/risks", nil, http.StatusOK)["phases"]) {
		got = append(got, str(p))
	}
	if len(want) < 2 || !slices.Equal(got, want) {
		t.Errorf("fasi del registro: %v, attese %v", got, want)
	}
}
