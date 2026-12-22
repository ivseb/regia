//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Portale dei fornitori: chi lavora per un fornitore lavora solo le vulnerabilità delle applicazioni che gli
// sono state affidate. Fuori dal perimetro, o con un'azione che non gli spetta, non cambia nulla; chi non è
// un fornitore non usa il portale; il fornitore di un'altra organizzazione non tocca i dati della prima.

const portalRegressionSupplierRoute = "POST /api/v1/supplier-portal/vulnerabilities/actions"

const portalRegressionSupplierActions = "/api/v1/supplier-portal/vulnerabilities/actions"

type portalRegressionSupplierOrg struct {
	admin, lead, supplier *user
	// orders è una vulnerabilità di un'applicazione affidata al fornitore, web di una che non lo è.
	orders, web string
}

// portalRegressionSupplierSetup prepara due organizzazioni, ciascuna con un fornitore a cui è affidata
// l'applicazione ORD (con una vulnerabilità media) mentre WEB resta fuori dall'affidamento.
func portalRegressionSupplierSetup(t *testing.T) (a, b *portalRegressionSupplierOrg, base string) {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(srv.Close)
	t.Cleanup(apiSrv.Close)
	stamp := strings.ReplaceAll(time.Now().Format("150405.000000"), ".", "")
	build := func(slug, cve string) *portalRegressionSupplierOrg {
		ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Fornitori " + slug, AdminEmail: "admin@" + slug + ".test",
			AdminPassword: testPassword, Provision: api.Provisioners()})
		if err != nil {
			t.Fatal(err)
		}
		email := func(n string) string { return n + "@" + slug + ".test" }
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: email("lead"), Name: "Lead", Password: testPassword, Roles: []string{"editor"}}); err != nil {
			t.Fatal(err)
		}
		paoloID, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: email("paolo"), Name: "Paolo del fornitore", Password: testPassword, MemberType: "supplier"})
		if err != nil {
			t.Fatal(err)
		}
		o := &portalRegressionSupplierOrg{admin: login(t, srv.URL, email("admin"), testPassword), lead: login(t, srv.URL, email("lead"), testPassword)}
		o.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": o.lead.member}, http.StatusCreated)
		csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
			"ORD;Gestione ordini;media;no;pubblici;Ordini;Commercio elettronico\n" +
			"WEB;Vetrina web;media;no;pubblici;;Commercio elettronico\n"
		o.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
		appKey := map[string]string{}
		for _, x := range o.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
			m := x.(map[string]any)
			appKey[m["code"].(string)] = m["key"].(string)
		}
		tok := o.admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
		push := func(path string, body map[string]any) {
			body["format"] = "regia.devsecops/v1"
			bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
		}
		for i, svc := range []map[string]any{{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"}, {"name": "shop-web", "repository": "shop/shop-web", "application": "WEB"}} {
			push("releases", map[string]any{"service": svc, "version": "1.0.0", "environment": "prod", "at": "2026-11-20T09:00:00Z"})
			id := cve + string(rune('1'+i))
			push("vuln-reports", map[string]any{"service": svc, "version": "1.0.0", "scanned_at": "2026-11-20T08:10:00Z", "report": map[string]any{"matches": []any{
				map[string]any{"vulnerability": map[string]any{"id": id, "severity": "Medium"},
					"artifact": map[string]any{"name": "moment", "version": "1.0.0", "type": "npm", "purl": "pkg:npm/moment@1.0.0"}}}}})
		}
		for _, it := range o.admin.do("GET", "/api/v1/devsecops/vuln/items?stage=all&limit=50", nil, http.StatusOK)["items"].([]any) {
			m := it.(map[string]any)
			switch m["cve"] {
			case cve + "1":
				o.orders = m["id"].(string)
			case cve + "2":
				o.web = m["id"].(string)
			}
		}
		if o.orders == "" || o.web == "" {
			t.Fatalf("vulnerabilità di partenza non trovate: %q %q", o.orders, o.web)
		}
		sup := o.admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "Nordsoft"}, http.StatusCreated)["id"].(string)
		if _, err := d.Owner.Exec(ctx, "insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)", ten.TenantID, sup, paoloID); err != nil {
			t.Fatal(err)
		}
		o.admin.do("POST", "/api/v1/suppliers/"+sup+"/assignments", map[string]any{"application": appKey["ORD"], "ends_on": time.Now().AddDate(0, 0, 90).Format(time.DateOnly)}, http.StatusCreated)
		// Il fornitore entra solo con il secondo fattore.
		o.supplier = anonClient(t, srv.URL)
		o.supplier.do("POST", "/api/v1/auth/login", map[string]any{"email": email("paolo"), "password": testPassword}, http.StatusOK)
		setup := o.supplier.do("POST", "/api/v1/auth/mfa/setup", nil, http.StatusOK)
		o.supplier.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, http.StatusOK)
		o.supplier.member = paoloID
		return o
	}
	return build("fpa-"+stamp, "CVE-2026-5100"), build("fpb-"+stamp, "CVE-2026-5200"), srv.URL
}

// stage dice a che punto è la vulnerabilità e a chi è assegnata, letta da chi amministra.
func (o *portalRegressionSupplierOrg) stage(t *testing.T, id string) string {
	t.Helper()
	r := o.admin.doRaw("GET", "/api/v1/devsecops/vuln/items/"+id, nil)
	r.expect(t, http.StatusOK)
	var m map[string]any
	if err := json.Unmarshal([]byte(r.body), &m); err != nil {
		t.Fatal(err)
	}
	s, _ := m["stage"].(string)
	a, _ := m["assignee_id"].(string)
	return s + "|" + a
}

func TestRegressionPortalSupplierAllowed(t *testing.T) {
	a, _, _ := portalRegressionSupplierSetup(t)
	before := a.stage(t, a.orders)
	portalRegressionDo(a.supplier, portalRegressionCall{method: "POST", path: portalRegressionSupplierActions,
		body: map[string]any{"ids": []string{a.orders}, "action": "take", "note": "dal fornitore"}}).expect(t, http.StatusOK)
	if after := a.stage(t, a.orders); after == before || !strings.Contains(after, a.supplier.member) {
		t.Fatalf("il fornitore ha preso in carico ma lo stato è %q (prima %q)", after, before)
	}
}

func TestRegressionPortalSupplierDenied(t *testing.T) {
	a, _, base := portalRegressionSupplierSetup(t)
	snap := func() string { return a.stage(t, a.orders) + "#" + a.stage(t, a.web) }
	before := snap()
	take := func(ids ...string) map[string]any {
		return map[string]any{"ids": ids, "action": "take", "note": "prova"}
	}
	for _, c := range []struct {
		label string
		who   *user
		body  map[string]any
		want  int
	}{
		{"chi amministra non è un fornitore", a.admin, take(a.orders), http.StatusForbidden},
		{"una persona interna non è un fornitore", a.lead, take(a.orders), http.StatusForbidden},
		{"senza sessione", anonClient(t, base), take(a.orders), http.StatusUnauthorized},
		{"vulnerabilità di un'applicazione non affidata", a.supplier, take(a.web), http.StatusNotFound},
		{"una fuori perimetro blocca tutto", a.supplier, take(a.orders, a.web), http.StatusNotFound},
		{"falso positivo non spetta al fornitore", a.supplier, map[string]any{"ids": []string{a.orders}, "action": "false_positive"}, http.StatusUnprocessableEntity},
		{"nessuna vulnerabilità indicata", a.supplier, map[string]any{"ids": []string{}, "action": "take"}, http.StatusUnprocessableEntity},
	} {
		portalRegressionDo(c.who, portalRegressionCall{method: "POST", path: portalRegressionSupplierActions, body: c.body}).expect(t, c.want)
		if after := snap(); after != before {
			t.Fatalf("%s: negata ma i dati sono cambiati:\n prima: %s\n dopo:  %s", c.label, before, after)
		}
	}
}

func TestRegressionPortalSupplierIsolated(t *testing.T) {
	a, b, _ := portalRegressionSupplierSetup(t)
	snap := func() string { return a.stage(t, a.orders) + "#" + a.stage(t, a.web) }
	before := snap()
	for _, c := range []struct {
		label string
		who   *user
	}{
		{"fornitore dell'altra organizzazione, con un perimetro suo", b.supplier},
		{"amministratore dell'altra organizzazione", b.admin},
	} {
		r := portalRegressionDo(c.who, portalRegressionCall{method: "POST", path: portalRegressionSupplierActions,
			body: map[string]any{"ids": []string{a.orders}, "action": "take", "note": "prova"}})
		if r.status != http.StatusNotFound && r.status != http.StatusForbidden {
			t.Fatalf("%s: stato %d, atteso 404 o 403: %s", c.label, r.status, r.body)
		}
		if after := snap(); after != before {
			t.Fatalf("%s ha cambiato i dati della prima organizzazione:\n prima: %s\n dopo:  %s", c.label, before, after)
		}
	}
	// Il fornitore dell'altra organizzazione riesce solo nel suo perimetro, e la prima resta com'era.
	portalRegressionDo(b.supplier, portalRegressionCall{method: "POST", path: portalRegressionSupplierActions,
		body: map[string]any{"ids": []string{b.orders}, "action": "take", "note": "prova"}}).expect(t, http.StatusOK)
	if after := snap(); after != before {
		t.Fatalf("l'azione nella seconda organizzazione ha toccato la prima:\n prima: %s\n dopo:  %s", before, after)
	}
}
