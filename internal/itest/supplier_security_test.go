//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/platform/tenant"
)

func TestSupplierSecurityHandoff(t *testing.T) {
	e := newChangeEnv(t, "fornsec", api.Provisioners())
	ctx := context.Background()
	sup := e.admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "Fornitore fittizio"}, http.StatusCreated)["id"].(string)
	person := func(name string) *user {
		t.Helper()
		email := name + "@" + e.slug + ".test"
		id, err := tenant.AddMember(ctx, e.d, tenant.MemberInput{TenantSlug: e.slug, Email: email, Name: name, Password: testPassword, MemberType: "supplier"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = e.d.Owner.Exec(ctx, "insert into supplier_members(tenant_id,supplier_id,member_id) values($1,$2,$3)", e.ten.TenantID, sup, id); err != nil {
			t.Fatal(err)
		}
		u := anonClient(t, e.srv.URL)
		u.do("POST", "/api/v1/auth/login", map[string]any{"email": email, "password": testPassword}, 200)
		setup := u.do("POST", "/api/v1/auth/mfa/setup", nil, 200)
		u.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, 200)
		u.member = id
		return u
	}
	alice, bob := person("alice"), person("bob")
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPOL;Polizze;alta\nSEC;Secondo;alta\n"}, 200)
	chg := func(app string) string {
		return e.admin.do("POST", "/api/v1/changes", map[string]any{"title": "Titolo interno", "class": "Normale", "applications": []string{app}}, 201)["key"].(string)
	}
	good, bad := chg("POL"), chg("SEC")
	test := e.admin.do("POST", "/api/v1/security-tests", map[string]any{"kind": "audit", "applications": []string{"POL"}, "scope": "Materiale interno non divulgabile"}, 201)["key"].(string)
	path := "/api/v1/security-tests/" + test + "/supplier-work"
	const portal = "/api/v1/supplier-portal/security-work"
	reports := "/api/v1/changes/" + good + "/external-reports"
	items := func(u *user, url string) []any { t.Helper(); return cList(u.do("GET", url, nil, 200)["items"]) }
	e.ao.do("GET", path, nil, 403)
	alice.do("GET", path, nil, 404)
	alice.do("GET", reports, nil, 404)
	e.admin.do("GET", portal, nil, 403)
	opts := e.admin.do("GET", path, nil, 200)
	if len(cList(opts["people"])) != 2 || len(cList(opts["changes"])) != 1 {
		t.Fatalf("destinatari o perimetro %v", opts)
	}
	in := map[string]any{"change_id": e.eid(bad), "member_id": alice.member, "scope": "Solo collaudo", "materials": "Estratto concesso", "expires_at": time.Now().Add(2 * time.Hour)}
	e.admin.do("POST", path, in, 409)
	in["change_id"] = e.eid(good)
	in["expires_at"] = time.Now().Add(-time.Hour)
	e.admin.do("POST", path, in, 422)
	in["expires_at"] = time.Now().Add(2 * time.Hour)
	assign := func() string { return e.admin.do("POST", path, in, 201)["id"].(string) }
	id := assign()
	e.admin.do("POST", path, in, 409)
	if len(items(bob, portal)) != 0 || len(cList(alice.do("GET", "/api/v1/supplier-portal", nil, 200)["applications"])) != 0 {
		t.Fatal("incarico esteso a terzi o alle applicazioni")
	}
	rec := items(alice, portal)
	dump, _ := json.Marshal(rec)
	if len(rec) != 1 || cObj(rec[0])["materials"] != "Estratto concesso" || strings.Contains(string(dump), "interno") || strings.Contains(string(dump), good) || strings.Contains(string(dump), test) || strings.Contains(string(dump), "change_id") {
		t.Fatalf("contenuto esterno %s", dump)
	}
	report := map[string]string{"report": "Verbale consegnato"}
	take := func(u *user, status int) { t.Helper(); u.do("POST", portal+"/"+id+"/take", nil, status) }
	give := func(u *user, status int) { t.Helper(); u.do("POST", portal+"/"+id+"/return", report, status) }
	decide := func(action string, status int) { t.Helper(); e.admin.do("POST", path+"/"+id+"/"+action, nil, status) }
	take(bob, 404)
	give(alice, 404)
	decide("approve", 409)
	take(alice, 204)
	take(alice, 404)
	decide("revoke", 204)
	give(alice, 404)
	if len(items(alice, portal)) != 0 {
		t.Fatal("revoca inefficace")
	}
	expire := func() {
		t.Helper()
		if _, err := e.d.Owner.Exec(ctx, `update supplier_security_work set created_at=created_at-interval '3 hours',taken_at=taken_at-interval '3 hours',submitted_at=submitted_at-interval '3 hours',expires_at=expires_at-interval '3 hours' where id=$1 and tenant_id=$2`, id, e.ten.TenantID); err != nil {
			t.Fatal(err)
		}
		if len(items(alice, portal)) != 0 {
			t.Fatal("visibile dopo la scadenza")
		}
	}
	id = assign()
	take(alice, 204)
	expire()
	give(alice, 404)
	id = assign()
	take(alice, 204)
	give(bob, 404)
	alice.do("POST", portal+"/"+id+"/return", map[string]any{"report": " "}, 422)
	give(alice, 204)
	give(alice, 404)
	if len(items(e.admin, reports)) != 0 {
		t.Fatal("rapporto visibile senza approvazione")
	}
	expire()
	e.ao.do("POST", path+"/"+id+"/approve", nil, 403)
	decide("approve", 204)
	decide("revoke", 409)
	decide("approve", 409)
	records := items(e.admin, reports)
	if len(records) != 1 || cObj(records[0])["test"] != test || cObj(records[0])["report"] != report["report"] || cObj(records[0])["approved_at"] == nil {
		t.Fatalf("evidenza approvata assente %v", records)
	}
	if len(items(e.ao, reports)) != 0 || len(items(e.admin, "/api/v1/changes/"+bad+"/external-reports")) != 0 {
		t.Fatal("evidenza fuori perimetro")
	}
}
