//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	setuphttp "regia/internal/api/setup"
	"regia/internal/platform/tenant"
)

const copyPath = "/api/v1/setup/copy"

// newOrg crea un'altra organizzazione completa della stessa amministratrice, come fa «Nuova organizzazione».
func newOrg(t *testing.T, a *adminEnv, suffix string) tenant.Created {
	t.Helper()
	out, err := tenant.Create(context.Background(), needDB(t), tenant.CreateInput{Company: true, Slug: a.slug + suffix, Name: "Org " + suffix,
		AdminEmail: a.email("admin"), AdminName: "Amministratrice", BaseCurrency: "EUR", Language: "it", Provision: setuphttp.Provisioners()})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Un'organizzazione nuova prende la configurazione di un'altra della stessa persona: arrivano struttura, processi, campi,
// comitati e norme; persone, budget e lavoro no. L'anteprima non scrive niente.
func TestSetupCopyFromAnotherOrganization(t *testing.T) {
	a := newAdminEnv(t)
	ctx := context.Background()
	from, to := newOrg(t, a, "-a"), newOrg(t, a, "-b")
	count := func(sql string, args ...any) int {
		t.Helper()
		var n int
		if err := needDB(t).Owner.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	c := login(t, a.base, a.email("admin"), testPassword)
	enter := func(id string) { c.do("POST", "/api/v1/me/tenant", map[string]any{"tenant_id": id}, http.StatusOK) }

	enter(from.TenantID)
	c.do("POST", startPath, map[string]any{"choice": "regulated", "finance": true}, 201)
	c.do("POST", "/api/v1/fields", map[string]any{"key": "ramo", "name": "Ramo assicurativo", "data_type": "string"}, http.StatusCreated)
	c.do("PUT", "/api/v1/fields/ramo/types/business_request", map[string]any{"required": false}, http.StatusOK)
	c.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta riservata dell'origine"}, http.StatusCreated)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := needDB(t).Owner.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into org_units(tenant_id,name,kind,parent_id) select $1,'Divisione Danni','division',id from org_units where tenant_id=$1 and kind='company'`, from.TenantID)
	exec(`insert into org_units(tenant_id,name,kind) values($1,'Programma in corso','program')`, from.TenantID)

	enter(to.TenantID)
	company := count("select count(*) from org_units where tenant_id=$1 and kind='company'", to.TenantID)
	sources := c.do("GET", copyPath, nil, 200)["items"].([]any)
	found := false
	for _, raw := range sources {
		found = found || raw.(map[string]any)["tenant_id"] == from.TenantID
	}
	if !found || len(sources) != 2 {
		t.Fatalf("organizzazioni da cui copiare: %v", sources)
	}
	types := count("select count(*) from element_types where tenant_id=$1", to.TenantID)
	pre := c.do("GET", copyPath+"/"+from.TenantID, nil, 200)
	if pre["applied"] != false || pre["new"].(float64) == 0 {
		t.Fatalf("anteprima: %v", pre)
	}
	if n := count("select count(*) from field_defs where tenant_id=$1 and key='ramo'", to.TenantID); n != 0 {
		t.Fatal("l'anteprima ha scritto")
	}
	res := c.do("POST", copyPath+"/"+from.TenantID, nil, 201)
	if res["applied"] != true || res["new"] != pre["new"] {
		t.Fatalf("copia diversa dall'anteprima: %v e %v", res["new"], pre["new"])
	}

	if n := count("select count(*) from element_types where tenant_id=$1", to.TenantID); n < types {
		t.Fatalf("tipi persi: %d su %d", n, types)
	}
	for what, sql := range map[string]string{
		"campo sul tipo":  "select count(*) from type_fields tf join field_defs f on f.tenant_id=tf.tenant_id and f.id=tf.field_id where tf.tenant_id=$1 and f.key='ramo'",
		"divisione":       "select count(*) from org_units u join org_units p on p.tenant_id=u.tenant_id and p.id=u.parent_id where u.tenant_id=$1 and u.name='Divisione Danni' and p.kind='company'",
		"norme attive":    "select count(*) from frameworks f join framework_versions v on v.framework_id=f.id join tenant_frameworks tf on tf.framework_version_id=v.id where tf.tenant_id=$1 and f.owner_tenant_id=$1 and f.key like '%dora%'",
		"scheda in corso": "select count(*) from scorecards where tenant_id=$1 and status='published'",
	} {
		if n := count(sql, to.TenantID); n != 1 {
			t.Errorf("%s: %d, attesa una", what, n)
		}
	}
	if n := count("select count(*) from org_units where tenant_id=$1 and kind='company'", to.TenantID); n != company {
		t.Errorf("l'azienda dell'arrivo non è rimasta la sua: %d", n)
	}
	for what, sql := range map[string]string{
		"lavoro":    "select count(*) from elements where tenant_id=$1",
		"programmi": "select count(*) from org_units where tenant_id=$1 and kind='program'",
		"persone":   "select count(*)-1 from members where tenant_id=$1",
	} {
		if n := count(sql, to.TenantID); n != 0 {
			t.Errorf("%s: %d, non si copia", what, n)
		}
	}
	if !doraApplies(t, to.TenantID) {
		t.Error("DORA non è rimasta accesa nella copia")
	}
	st := c.do("GET", "/api/v1/setup", nil, 200)
	if st["fresh"] != false || st["start"] != "regulated" {
		t.Errorf("stato dopo la copia: %v", st)
	}
	// I moduli dell'anteprima sono quelli che poi l'elenco conta come accesi, anche se nessuno li ha mai scelti.
	shown, counted := 0, 0
	for _, raw := range pre["items"].([]any) {
		if raw.(map[string]any)["kind"] == "module" {
			shown++
		}
	}
	for _, raw := range st["steps"].([]any) {
		if step := raw.(map[string]any); step["key"] == "modules" {
			counted = int(step["count"].(float64))
		}
	}
	if shown == 0 || shown != counted {
		t.Errorf("moduli: %d nell'anteprima, %d nell'elenco", shown, counted)
	}
	for id, action := range map[string]string{to.TenantID: "setup.copy.apply", from.TenantID: "setup.copy.source"} {
		if n := count("select count(*) from audit_log where tenant_id=$1 and action=$2", id, action); n != 1 {
			t.Errorf("registro di %s: %d", action, n)
		}
	}

	// La configurazione copiata funziona: una richiesta si apre e prende il suo processo.
	c.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Prima richiesta"}, http.StatusCreated)
	// Da qui in poi c'è lavoro: non si propone più, e chiederla lo stesso è un errore.
	if n := len(c.do("GET", copyPath, nil, 200)["items"].([]any)); n != 0 {
		t.Errorf("con del lavoro dentro la copia si propone ancora: %d", n)
	}
	c.do("POST", copyPath+"/"+from.TenantID, nil, http.StatusUnprocessableEntity)
}

// Si copia solo da un'organizzazione che si amministra, e la proposta non ne rivela altre.
func TestSetupCopyNeedsAdminOnBothSides(t *testing.T) {
	a, other := newAdminEnv(t), newAdminEnv(t)
	if items := a.admin.do("GET", copyPath, nil, 200)["items"].([]any); len(items) != 0 {
		t.Fatalf("organizzazioni di altri: %v", items)
	}
	a.admin.do("GET", copyPath+"/"+other.ten.TenantID, nil, http.StatusNotFound)
	a.admin.do("POST", copyPath+"/"+other.ten.TenantID, nil, http.StatusNotFound)
	viewer := newOrg(t, a, "-v")
	if _, err := needDB(t).Owner.Exec(context.Background(), "delete from role_assignments where tenant_id=$1", viewer.TenantID); err != nil {
		t.Fatal(err)
	}
	c := login(t, a.base, a.email("admin"), testPassword)
	c.do("POST", "/api/v1/me/tenant", map[string]any{"tenant_id": a.ten.TenantID}, http.StatusOK)
	c.do("POST", copyPath+"/"+viewer.TenantID, nil, http.StatusNotFound)
}
