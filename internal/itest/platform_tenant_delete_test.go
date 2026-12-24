//go:build devtools

package itest

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// tenantRows conta le righe di un'organizzazione in ogni tabella che ne tiene, solo dove ce ne sono.
func tenantRows(t *testing.T, tenantID string) map[string]int {
	t.Helper()
	ctx := context.Background()
	d := needDB(t)
	rows, err := d.Owner.Query(ctx, `select c.oid::regclass::text from pg_class c
		join pg_attribute a on a.attrelid = c.oid and a.attname = 'tenant_id' and not a.attisdropped
		where c.relnamespace = 'public'::regnamespace and c.relkind in ('r', 'p') and not c.relispartition`)
	if err != nil {
		t.Fatal(err)
	}
	tables, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, table := range tables {
		var n int
		if err := d.Owner.QueryRow(ctx, fmt.Sprintf(`select count(*) from %s where tenant_id = $1`, table), tenantID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n > 0 {
			out[table] = n
		}
	}
	return out
}

// expectTenantPurged sospende ed elimina un'organizzazione, poi controlla che non ne resti niente e che un'altra
// non abbia perso una riga.
func expectTenantPurged(t *testing.T, tenantID, otherID string) {
	t.Helper()
	ctx := context.Background()
	d := needDB(t)
	var slug, account string
	if err := d.Owner.QueryRow(ctx, `select t.slug, m.account_id::text from tenants t join members m on m.tenant_id = t.id
		where t.id = $1 and m.account_id is not null limit 1`, tenantID).Scan(&slug, &account); err != nil {
		t.Fatal(err)
	}
	by := tenant.Actor{AccountID: account}
	before, other := tenantRows(t, tenantID), tenantRows(t, otherID)
	if len(before) == 0 {
		t.Fatal("l'organizzazione di prova è vuota: la prova non dice niente")
	}
	if err := tenant.SetStatus(ctx, d, tenantID, "suspended", by); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.Delete(ctx, d, tenantID, slug, by); err != nil {
		t.Fatalf("eliminazione di un'organizzazione con %d tabelle piene: %v", len(before), err)
	}
	if left := tenantRows(t, tenantID); len(left) > 0 {
		t.Errorf("righe rimaste: %v", left)
	}
	if now := tenantRows(t, otherID); !maps.Equal(now, other) {
		t.Errorf("l'altra organizzazione è cambiata: prima %v, dopo %v", other, now)
	}
}

// Eliminare un'organizzazione dall'interfaccia: solo il superamministratore, solo se è sospesa e riscrivendo
// l'identificativo. Gli account restano, l'identificativo torna libero e resta scritto chi l'ha eliminata.
func TestDeleteOrganization(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	base := strings.ReplaceAll("del-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: base, Name: "Base", AdminEmail: "super@" + base + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	if err := tenant.SetPlatformAdmin(ctx, d, "super@"+base+".test", true); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	sup := login(t, srv.URL, "super@"+base+".test", testPassword)

	slug := base + "-x"
	create := func() string {
		return sup.do("POST", "/api/v1/platform/tenants", map[string]any{"name": "Da eliminare", "slug": slug}, http.StatusCreated)["tenant_id"].(string)
	}
	id := create()
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "solo@" + base + ".test", Name: "Solo", Password: testPassword, Roles: []string{"tenant_admin"}}); err != nil {
		t.Fatal(err)
	}
	solo := login(t, srv.URL, "solo@"+base+".test", testPassword)
	solo.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Una richiesta"}, http.StatusCreated)

	path := "/api/v1/platform/tenants/" + id
	refuse := func(u *user, confirm string, status int, code string) {
		t.Helper()
		if got := u.do("POST", path+"/delete", map[string]any{"confirm": confirm}, status)["code"]; got != code {
			t.Fatalf("rifiuto: %v, atteso %s", got, code)
		}
	}
	// Chi amministra l'organizzazione ma non l'istanza non la elimina.
	refuse(solo, slug, http.StatusForbidden, "platform.admin_required")
	refuse(sup, slug, http.StatusConflict, "platform.delete_requires_suspended")
	sup.do("POST", path+"/suspend", nil, http.StatusOK)
	refuse(sup, "Da eliminare", http.StatusUnprocessableEntity, "platform.delete_confirm_mismatch")
	if len(tenantRows(t, id)) == 0 {
		t.Fatal("un rifiuto non deve togliere niente")
	}
	sup.do("POST", path+"/delete", map[string]any{"confirm": slug}, http.StatusNoContent)
	if left := tenantRows(t, id); len(left) > 0 {
		t.Fatalf("righe rimaste: %v", left)
	}
	refuse(sup, slug, http.StatusNotFound, "platform.tenant_not_found")

	// Resta la traccia, con chi l'ha eliminata, e l'account di chi era solo lì.
	var trace map[string]any
	for _, x := range sup.do("GET", "/api/v1/platform/tenants", nil, http.StatusOK)["deleted"].([]any) {
		if m := x.(map[string]any); m["slug"] == slug {
			trace = m
		}
	}
	if trace == nil || trace["name"] != "Da eliminare" || trace["members"] != float64(2) || trace["deleted_by"] == "" {
		t.Fatalf("traccia dell'eliminazione: %v", trace)
	}
	if _, me := loginWithoutOrg(t, srv.URL, "solo@"+base+".test"); me["active_tenant"] != nil {
		t.Fatalf("organizzazione attiva di chi non ne ha più: %v", me["active_tenant"])
	}
	// Lo stesso identificativo si può usare di nuovo, da zero.
	if next := create(); next == id {
		t.Fatal("la nuova organizzazione deve essere un'altra")
	}
}

// Togliendo i movimenti di costo il database ricalcola i totali: l'eliminazione deve reggere anche le righe che
// rinascono in una tabella già svuotata.
func TestDeleteOrganizationWithCosts(t *testing.T) {
	e := newBudgetEnv(t, "delc")
	other := newBudgetEnv(t, "delo")
	r := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Con costi"}, http.StatusCreated)
	for _, amount := range []int{10_000, 25_000} {
		e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": r["key"], "cost_category_id": e.categories()["CONS"],
			"amount_cents": amount, "entry_date": "2026-03-10", "kind": "actual", "source": "invoice", "source_ref": fmt.Sprintf("F-%d", amount), "description": "Fornitura"}, http.StatusCreated)
	}
	if n := tenantRows(t, e.tenantID)["cost_rollups"]; n == 0 {
		t.Fatal("nessun totale dei costi: la prova non dice niente")
	}
	expectTenantPurged(t, e.tenantID, other.tenantID)
}

// Un ruolo scelto come ruolo dei membri di un'unità si cancella: l'unità resta, senza quel ruolo.
func TestDeleteRoleUsedByUnit(t *testing.T) {
	e := newAdminEnv(t)
	ctx := context.Background()
	d := needDB(t)
	role := e.admin.do("POST", "/api/v1/admin/roles", map[string]any{"name": "Ruolo dell'unità", "permissions": []string{"element.read"}}, http.StatusCreated)["id"].(string)
	var unit string
	if err := d.Owner.QueryRow(ctx, `insert into org_units (tenant_id, name, kind, member_role_id) values ($1, 'Unità', 'team', $2) returning id::text`,
		e.ten.TenantID, role).Scan(&unit); err != nil {
		t.Fatal(err)
	}
	e.admin.do("DELETE", "/api/v1/admin/roles/"+role, nil, http.StatusNoContent)
	var free bool
	if err := d.Owner.QueryRow(ctx, `select member_role_id is null from org_units where tenant_id = $1 and id = $2`, e.ten.TenantID, unit).Scan(&free); err != nil || !free {
		t.Fatalf("unità dopo la cancellazione del ruolo: %v %v", free, err)
	}
}
