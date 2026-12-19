//go:build devtools

package itest

import (
	"context"
	"net/http"
	"testing"

	"regia/internal/platform/tenant"
)

// L'accesso a una Discovery è un incarico: per sé, tramite un gruppo o tramite un'unità, con scadenza,
// revoca e motivo; la tabella dei membri non esiste più.
func TestDiscoveryAccessIsAssignment(t *testing.T) {
	e := newSGEnv(t, "dsasg")
	ctx := context.Background()
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	a.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"discovery": true}}, 200)
	group := a.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Redazione"}, 201)["id"].(string)
	unit := a.do("POST", "/api/v1/org/units", map[string]any{"name": "Ufficio studi", "kind": "department"}, http.StatusCreated)["id"].(string)
	owner := e.member("anna", tenant.MemberInput{Roles: []string{"editor"}})
	reader := e.member("luca", tenant.MemberInput{Roles: []string{"viewer"}})
	viaGroup := e.member("gina", tenant.MemberInput{Roles: []string{"viewer"}, Groups: []string{"Redazione"}})
	viaUnit := e.member("ugo", tenant.MemberInput{Roles: []string{"viewer"}})
	stranger := e.member("ignoto", tenant.MemberInput{Roles: []string{"editor"}})
	if _, err := testDB.Owner.Exec(ctx, `insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)`, e.tenantID, unit, viaUnit.member); err != nil {
		t.Fatal(err)
	}
	const path = "/api/v1/discovery"
	post := func(u *user, url string, rev int, action string, body map[string]any, status int) map[string]any {
		if body == nil {
			body = map[string]any{}
		}
		body["action"], body["rev"], body["tenant"] = action, rev, e.tenantID
		return u.do("POST", url, body, status)
	}
	post(a, path, 0, "grant", map[string]any{"member": owner.member}, 200)
	id := post(owner, path, 0, "create", map[string]any{"title": "Visione", "text": "Obiettivo"}, 200)["id"].(string)
	url := path + "/" + id
	view := func(u *user, status int) map[string]any { return u.do("GET", url, nil, status) }
	count := func(q string, args ...any) (n int) {
		t.Helper()
		if err := testDB.Owner.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}

	// Senza motivo, con un livello inventato o per il proprietario non si assegna nulla.
	post(owner, url, 1, "invite", map[string]any{"member": reader.member, "access": "read"}, 422)
	post(owner, url, 1, "invite", map[string]any{"member": reader.member, "access": "root", "reason": "x"}, 403)
	post(owner, url, 1, "invite", map[string]any{"member": owner.member, "access": "read", "reason": "x"}, 409)
	view(reader, 404)

	post(owner, url, 1, "invite", map[string]any{"member": reader.member, "access": "read", "reason": "Rilettura del verbale"}, 200)
	if got := view(reader, 200)["space"].(map[string]any)["access"]; got != "read" {
		t.Fatalf("accesso %v", got)
	}
	post(reader, url, 2, "source", map[string]any{"kind": "minutes", "title": "Verbale", "text": "Prova", "consent": true}, 403)
	post(reader, url, 2, "invite", map[string]any{"member": stranger.member, "access": "read", "reason": "x"}, 403)
	if n := count(`select count(*) from role_assignments ra join roles r on r.id = ra.role_id
		where ra.tenant_id = $1 and ra.discovery_id = $2 and r.key = 'discovery_reader' and ra.member_id = $3 and ra.reason = 'Rilettura del verbale'`,
		e.tenantID, id, reader.member); n != 1 {
		t.Fatalf("incarichi %d", n)
	}
	if n := count(`select count(*) from pg_class where relname in ('discovery_members', 'group_navigation')`); n != 0 {
		t.Fatal("tabelle ancora presenti")
	}
	// Un incarico sulla Discovery non è un incarico sull'organizzazione.
	if n := count(`select count(*) from role_assignments where tenant_id = $1 and member_id = $2 and discovery_id is null`, e.tenantID, reader.member); n != 1 {
		t.Fatalf("incarichi d'organizzazione di chi legge: %d", n)
	}

	// Cambiare livello chiude l'incarico precedente e ne apre uno nuovo.
	post(owner, url, 2, "invite", map[string]any{"member": reader.member, "access": "edit", "reason": "Ora scrive"}, 200)
	if got := view(reader, 200)["space"].(map[string]any)["access"]; got != "edit" {
		t.Fatalf("accesso %v", got)
	}
	if n := count(`select count(*) from role_assignments where discovery_id = $1 and member_id = $2 and revoked_at is null`, id, reader.member); n != 1 {
		t.Fatalf("incarichi validi %d", n)
	}
	if n := count(`select count(*) from role_assignments where discovery_id = $1 and member_id = $2 and revoked_at is not null and revoke_reason = 'Ora scrive' and revoked_by = $3`, id, reader.member, owner.member); n != 1 {
		t.Fatalf("incarichi chiusi %d", n)
	}

	// Gruppo e unità tengono l'incarico per tutte le persone che ne fanno parte.
	view(viaGroup, 404)
	view(viaUnit, 404)
	post(owner, url, 3, "invite", map[string]any{"group": group, "access": "read", "reason": "La redazione legge"}, 200)
	post(owner, url, 4, "invite", map[string]any{"holder_unit": unit, "access": "read", "reason": "L'ufficio legge"}, 200)
	view(viaGroup, 200)
	view(viaUnit, 200)
	view(stranger, 404)

	// Un incarico scaduto non vale più.
	if _, err := testDB.Owner.Exec(ctx, `update role_assignments set expires_at = now() - interval '1 hour', valid_from = now() - interval '2 hours'
		where discovery_id = $1 and group_id = $2`, id, group); err != nil {
		t.Fatal(err)
	}
	view(viaGroup, 404)
	view(viaUnit, 200)

	// Revocare serve il motivo e chiude l'incarico senza cancellarlo.
	var assignment string
	for _, p := range view(owner, 200)["people"].([]any) {
		if row := p.(map[string]any); row["holder_id"] == reader.member {
			assignment = row["id"].(string)
		}
	}
	if assignment == "" {
		t.Fatal("incarico non elencato")
	}
	post(owner, url, 5, "revoke", map[string]any{"id": assignment}, 422)
	post(owner, url, 5, "revoke", map[string]any{"id": assignment, "reason": "Ha finito"}, 200)
	view(reader, 404)
	if n := count(`select count(*) from role_assignments where id = $1 and revoked_at is not null and revoke_reason = 'Ha finito'`, assignment); n != 1 {
		t.Fatal("revoca non registrata")
	}
	if n := count(`select count(*) from audit_log where tenant_id = $1 and action in ('assignment.create', 'assignment.revoke') and entity_type = 'role_assignment'`, e.tenantID); n < 4 {
		t.Fatalf("registro: %d", n)
	}

	// Chi amministra passa dall'accesso d'emergenza, con motivazione e registro.
	view(a, 404)
	post(a, url, 0, "override", map[string]any{"text": "Verifica accessi su richiesta del titolare"}, 200)
	view(a, 200)

	// I ruoli di sistema ci sono anche nelle organizzazioni nuove, senza permessi e senza altri ambiti.
	if n := count(`select count(*) from roles where tenant_id = $1 and key in ('discovery_reader', 'discovery_editor', 'discovery_publisher')
		and scopes = '{discovery}' and permissions = '{}'`, e.tenantID); n != 3 {
		t.Fatalf("ruoli di sistema %d", n)
	}
	if _, err := testDB.Owner.Exec(ctx, `update roles set permissions = '{*}' where tenant_id = $1 and key = 'discovery_reader'`, e.tenantID); err == nil {
		t.Fatal("un ruolo della Discovery non deve poter avere permessi")
	}
}

// Il menu segue i permessi e gli incarichi della persona: non esiste più un elenco di moduli per gruppo.
func TestMenuFollowsPermissions(t *testing.T) {
	e := newSGEnv(t, "menunav")
	a := login(t, e.srv.URL, "admin@"+e.slug+".test", testPassword)
	a.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Acquisti"}, 201)
	inGroup := e.member("giulia", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Acquisti"}})
	plain := e.member("piero", tenant.MemberInput{Roles: []string{"editor"}})
	active := func(u *user) map[string]any {
		return u.do("GET", "/api/v1/me", nil, 200)["active_tenant"].(map[string]any)
	}
	g, p := active(inGroup), active(plain)
	if _, ok := g["navigation_modules"]; ok {
		t.Fatal("il menu non dipende più dal gruppo")
	}
	if len(g["permissions"].([]any)) != len(p["permissions"].([]any)) || len(g["permissions"].([]any)) == 0 {
		t.Fatalf("permessi diversi: %v / %v", g["permissions"], p["permissions"])
	}
	for k, on := range p["modules"].(map[string]any) {
		if g["modules"].(map[string]any)[k] != on {
			t.Fatalf("modulo %s diverso", k)
		}
	}
	if r := a.doRaw("GET", "/api/v1/tenant/navigation", nil); r.status < 400 {
		t.Fatalf("la rotta del menu per gruppo risponde ancora: %d", r.status)
	}
}
