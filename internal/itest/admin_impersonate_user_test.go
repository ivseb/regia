//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Simulare un utente (docs/impersonate-user.md): chi amministra entra nei panni di un'altra persona.
//
//   - sceglie da un elenco che dice chi è ogni persona (ruoli, profili) e non contiene lui;
//   - da quel momento è la persona: i suoi permessi, solo questa organizzazione, niente amministrazione;
//   - non tocca l'identità della persona (token, secondo fattore, cambio di organizzazione);
//   - l'audit dice chi c'era davvero, sull'avvio, sulla fine e su ogni azione fatta nel frattempo;
//   - passa a un'altra persona senza tornare se stesso, e torna amministratore con tutti i suoi poteri;
//   - chi non amministra non simula nessuno; una persona sospesa chiude la simulazione da sola.
func TestSimulateUser(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("simu-"+time.Now().Format("150405.000"), ".", "")
	altro := slug + "b"
	for _, s := range []string{slug, altro} {
		if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: s, Name: "Simula " + s, AdminEmail: "admin@" + s + ".test",
			AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
			t.Fatal(err)
		}
	}
	pmEmail, secEmail := "pm@"+slug+".test", "sec@"+slug+".test"
	for _, m := range []tenant.MemberInput{
		{TenantSlug: slug, Email: pmEmail, Name: "Paola Marini", Password: testPassword, Roles: []string{"editor"}},
		{TenantSlug: slug, Email: secEmail, Name: "Sergio Conti", Password: testPassword, Roles: []string{"security_ops"}},
		{TenantSlug: slug, Email: "forn@" + slug + ".test", Name: "Franca Esterni", Password: testPassword, MemberType: "supplier"},
		// La stessa persona lavora anche in un'altra organizzazione: simulandola non ci si entra.
		{TenantSlug: altro, Email: pmEmail, Name: "Paola Marini", Roles: []string{"editor"}},
	} {
		if _, err := tenant.AddMember(ctx, d, m); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	pm := login(t, srv.URL, pmEmail, testPassword)
	sec := login(t, srv.URL, secEmail, testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	code := func(m map[string]any) string { s, _ := m["code"].(string); return s }
	perms := func(me map[string]any) []string {
		out := []string{}
		for _, p := range list(obj(me["active_tenant"])["permissions"]) {
			out = append(out, p.(string))
		}
		return out
	}

	// Chi non amministra non vede l'elenco e non simula nessuno.
	pm.do("GET", "/api/v1/admin/impersonation/people", nil, http.StatusForbidden)
	pm.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": sec.member}, http.StatusForbidden)

	// L'elenco dice chi è ogni persona e non contiene chi amministra.
	people := list(admin.do("GET", "/api/v1/admin/impersonation/people", nil, http.StatusOK)["items"])
	byID := map[string]map[string]any{}
	for _, it := range people {
		byID[obj(it)["member_id"].(string)] = obj(it)
	}
	if _, ok := byID[admin.member]; ok {
		t.Fatal("l'elenco contiene chi amministra")
	}
	secRow := byID[sec.member]
	if secRow == nil || byID[pm.member] == nil {
		t.Fatalf("mancano le persone nell'elenco: %v", people)
	}
	if !slices.Contains(list(secRow["profiles"]), any("security")) {
		t.Fatalf("Sergio non risulta della sicurezza: %v", secRow["profiles"])
	}
	if roles := list(secRow["roles"]); len(roles) != 1 || obj(roles[0])["key"] != "security_ops" || obj(roles[0])["name"] == "" {
		t.Fatalf("ruoli di Sergio: %v", roles)
	}
	if secRow["email"] != secEmail || secRow["admin"] != false {
		t.Fatalf("dati di Sergio: %v", secRow)
	}

	// Se stessi e persone inesistenti non si simulano.
	if c := code(admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": admin.member}, http.StatusUnprocessableEntity)); c != "impersonation.self" {
		t.Fatalf("codice %q", c)
	}
	if c := code(admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": "00000000-0000-4000-8000-000000000000"}, http.StatusUnprocessableEntity)); c != "impersonation.target" {
		t.Fatalf("codice %q", c)
	}

	// Entra come Paola: è lei, in questa sola organizzazione, senza amministrazione.
	admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": pm.member}, http.StatusNoContent)
	me := admin.do("GET", "/api/v1/me", nil, http.StatusOK)
	if me["email"] != pmEmail || obj(me["active_tenant"])["member_id"] != pm.member {
		t.Fatalf("simulando Paola /me dice %v", me)
	}
	if by := obj(me["impersonated_by"]); by["member_id"] != admin.member || by["email"] != "admin@"+slug+".test" {
		t.Fatalf("impersonated_by: %v", me["impersonated_by"])
	}
	if len(list(me["tenants"])) != 1 || me["is_platform_admin"] == true {
		t.Fatalf("la simulazione esce dall'organizzazione: %v", me["tenants"])
	}
	if p := perms(me); slices.Contains(p, "*") || slices.Contains(p, "tenant.admin") {
		t.Fatalf("simulando Paola restano i permessi di chi amministra: %v", p)
	}
	admin.do("GET", "/api/v1/admin/members", nil, http.StatusForbidden)

	// L'identità di Paola non si tocca: niente token, niente cambio di organizzazione.
	for _, call := range []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/v1/me/tokens", map[string]any{"name": "x", "expires_in_days": 1}},
		{"POST", "/api/v1/me/tenant", map[string]any{"tenant_id": obj(list(me["tenants"])[0])["tenant_id"]}},
		{"POST", "/api/v1/me/mfa/setup", nil},
	} {
		if c := code(admin.do(call.method, call.path, call.body, http.StatusForbidden)); c != "auth.impersonating" {
			t.Fatalf("%s %s: codice %q", call.method, call.path, c)
		}
	}

	// Un'azione fatta nei panni di Paola: resta a suo nome, e l'audit dice chi c'era davvero.
	day := time.Now().AddDate(0, 0, 3).Format("2006-01-02")
	admin.do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": sec.member, "from": day, "to": day}, http.StatusCreated)

	// L'elenco resta aperto durante la simulazione e segna la persona corrente; si passa a Sergio senza tornare indietro.
	for _, it := range list(admin.do("GET", "/api/v1/admin/impersonation/people", nil, http.StatusOK)["items"]) {
		if row := obj(it); row["current"] != (row["member_id"] == pm.member) {
			t.Fatalf("persona corrente sbagliata: %v", row)
		}
	}
	admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": sec.member}, http.StatusNoContent)
	if me := admin.do("GET", "/api/v1/me", nil, http.StatusOK); me["email"] != secEmail || obj(me["impersonated_by"])["member_id"] != admin.member {
		t.Fatalf("simulando Sergio /me dice %v", me)
	}

	// Una persona di un fornitore: resta chiusa nel suo perimetro, ma chi amministra ne esce (elenco e cambio compresi).
	var forn string
	for id, row := range byID {
		if row["member_type"] == "supplier" {
			forn = id
		}
	}
	admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": forn}, http.StatusNoContent)
	if c := code(admin.do("GET", "/api/v1/elements", nil, http.StatusNotFound)); c != "perimeter.outside" {
		t.Fatalf("simulando un fornitore si esce dal perimetro: %q", c)
	}
	admin.do("GET", "/api/v1/admin/impersonation/people", nil, http.StatusOK)
	admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": sec.member}, http.StatusNoContent)

	// Torna se stesso: amministratore come prima, con tutti i suoi poteri.
	admin.do("DELETE", "/api/v1/admin/impersonation", nil, http.StatusNoContent)
	me = admin.do("GET", "/api/v1/me", nil, http.StatusOK)
	if me["email"] != "admin@"+slug+".test" || me["impersonated_by"] != nil || !slices.Contains(perms(me), "*") && !slices.Contains(perms(me), "tenant.admin") {
		t.Fatalf("dopo la simulazione /me dice %v", me)
	}
	admin.do("GET", "/api/v1/admin/members", nil, http.StatusOK)
	admin.do("DELETE", "/api/v1/admin/impersonation", nil, http.StatusNoContent) // senza simulazione non fa nulla

	// Audit: avvio e fine a nome di chi amministra; la delega a nome di Paola, con chi la simulava.
	events := func(action string) []map[string]any {
		out := []map[string]any{}
		for _, it := range list(admin.do("GET", "/api/v1/audit?action="+action, nil, http.StatusOK)["items"]) {
			if obj(it)["action"] == action {
				out = append(out, obj(it))
			}
		}
		return out
	}
	starts := events("auth.impersonation.start")
	if len(starts) != 4 {
		t.Fatalf("avvii nell'audit: %d", len(starts))
	}
	for _, e := range append(starts, events("auth.impersonation.stop")...) {
		if e["actor_member_id"] != admin.member || obj(e["payload"])["impersonated_by"] != nil {
			t.Fatalf("evento di simulazione non a nome di chi amministra: %v", e)
		}
	}
	if stops := events("auth.impersonation.stop"); len(stops) != 1 || stops[0]["entity_id"] != sec.member {
		t.Fatalf("fine nell'audit: %v", stops)
	}
	var found bool
	for _, e := range list(admin.do("GET", "/api/v1/audit?actor="+pm.member, nil, http.StatusOK)["items"]) {
		if by := obj(obj(e)["payload"])["impersonated_by"]; by != nil {
			if by != admin.member {
				t.Fatalf("impersonated_by: %v", by)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("l'azione fatta nei panni di Paola non dice chi c'era davvero")
	}

	// L'anteprima ha la visibilità del profilo scelto ma non può modificare i dati, nemmeno
	// avviando una simulazione operativa dalla stessa sessione.
	preview := map[string]any{"member_id": pm.member, "read_only": true}
	admin.do("POST", "/api/v1/admin/impersonation", preview, http.StatusNoContent)
	me = admin.do("GET", "/api/v1/me", nil, http.StatusOK)
	if me["email"] != pmEmail || obj(me["impersonated_by"])["read_only"] != true {
		t.Fatalf("anteprima Paola: %v", me)
	}
	admin.do("GET", "/api/v1/elements", nil, http.StatusOK)
	admin.do("GET", "/api/v1/admin/members", nil, http.StatusForbidden)
	for _, method := range []string{"POST", "PATCH", "PUT", "DELETE"} {
		if c := code(admin.do(method, "/api/v1/me/delegations", map[string]any{"to_member_id": sec.member, "from": day, "to": day}, http.StatusForbidden)); c != "impersonation.read_only" {
			t.Fatalf("anteprima %s: %q", method, c)
		}
	}
	// La domanda al gate è una lettura anche se arriva in POST: chi guarda in anteprima vede la stessa risposta.
	admin.do("POST", "/api/v1/devsecops/gate/release", map[string]any{"items": []any{}}, http.StatusOK)
	admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": sec.member}, http.StatusForbidden)
	admin.do("DELETE", "/api/v1/admin/impersonation", nil, http.StatusNoContent)
	admin.do("GET", "/api/v1/admin/members", nil, http.StatusOK)
	if !slices.ContainsFunc(events("auth.impersonation.start"), func(e map[string]any) bool {
		return e["entity_id"] == pm.member && e["actor_member_id"] == admin.member && obj(e["payload"])["read_only"] == true
	}) {
		t.Fatal("manca l'anteprima nell'audit")
	}

	// La persona viene sospesa durante la simulazione: la sessione torna da sola a chi amministra.
	admin.do("POST", "/api/v1/admin/impersonation", preview, http.StatusNoContent)
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		_, err := tx.Exec(ctx, "update members set status = 'suspended', suspended_source = 'admin' where id = $1", pm.member)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	// La prima operazione dopo la revoca non deve riuscire come amministratore.
	admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": sec.member}, http.StatusForbidden)
	if me := admin.do("GET", "/api/v1/me", nil, http.StatusOK); me["email"] != "admin@"+slug+".test" || me["impersonated_by"] != nil {
		t.Fatalf("persona sospesa, ma la simulazione continua: %v", me)
	}
	if c := code(admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": pm.member}, http.StatusUnprocessableEntity)); c != "impersonation.target" {
		t.Fatalf("codice %q", c)
	}

	// Anche persone presenti in due organizzazioni non portano l'anteprima dalla prima
	// alla seconda durante il cambio automatico conseguente a una sospensione.
	for _, m := range []tenant.MemberInput{
		{TenantSlug: altro, Email: "admin@" + slug + ".test", Name: "Admin", Roles: []string{"tenant_admin"}},
		{TenantSlug: altro, Email: secEmail, Name: "Sergio Conti", Roles: []string{"security_ops"}},
	} {
		if _, err := tenant.AddMember(ctx, d, m); err != nil {
			t.Fatal(err)
		}
	}
	real := admin.do("GET", "/api/v1/me", nil, http.StatusOK)
	old := obj(real["active_tenant"])["tenant_id"].(string)
	admin.do("POST", "/api/v1/admin/impersonation", map[string]any{"member_id": sec.member, "read_only": true}, http.StatusNoContent)
	if err := tenant.SetStatus(ctx, d, old, "suspended", tenant.Actor{AccountID: real["account_id"].(string)}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		next := admin.do("GET", "/api/v1/me", nil, http.StatusOK)
		if next["account_id"] != real["account_id"] || obj(next["active_tenant"])["tenant_id"] == old || next["impersonated_by"] != nil {
			t.Fatalf("il cambio di organizzazione non ha chiuso l'anteprima: %v", next)
		}
	}
}
