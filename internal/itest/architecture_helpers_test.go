//go:build devtools

// Ambiente e aiuti per le prove dell'architettura aziendale.

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/tenant"
)

type eaEnv struct {
	t     *testing.T
	url   string
	slug  string
	admin *user
	arch  *user
	view  *user
	req   *user
	dm    *user
	apps  map[string]map[string]any // per codice
}

// newEAEnv crea un tenant con demand e architettura, le persone di prova e il catalogo
// di sei applicazioni (A-F) con due asset.
func newEAEnv(t *testing.T, srvURL, prefix string) *eaEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll(prefix+"-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "EA " + prefix, AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision},
	}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"arch": {Roles: []string{"architect"}},
		"view": {Roles: []string{"viewer"}},
		"dm":   {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"req":  {MemberType: "requester", Roles: []string{"requester"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	e := &eaEnv{t: t, url: srvURL, slug: slug, apps: map[string]map[string]any{}}
	e.admin = login(t, srvURL, "admin@"+slug+".test", testPassword)
	e.arch = login(t, srvURL, "arch@"+slug+".test", testPassword)
	e.view = login(t, srvURL, "view@"+slug+".test", testPassword)
	e.req = login(t, srvURL, "req@"+slug+".test", testPassword)
	e.dm = login(t, srvURL, "dm@"+slug+".test", testPassword)
	csv := "codice;nome;criticita;funzione_critica;team;asset\n" +
		"A;Home banking;critica;sì;Web;Canali digitali\n" +
		"B;API conti;alta;sì;Integrazioni;Canali digitali\n" +
		"C;Core conti;critica;sì;Core;\n" +
		"D;Anagrafe clienti;alta;no;Core;\n" +
		"E;Motore antifrode;alta;sì;Sicurezza;\n" +
		"F;Data warehouse;media;no;Dati;Reportistica\n"
	if rep := e.arch.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK); rep["created"].(float64) != 6 {
		t.Fatalf("catalogo: %v", rep)
	}
	for _, a := range e.arch.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		m := a.(map[string]any)
		e.apps[m["code"].(string)] = m
	}
	return e
}

func (e *eaEnv) id(code string) string { return e.apps[code]["id"].(string) }

func eaItems(m map[string]any) []map[string]any {
	out := []map[string]any{}
	for _, it := range m["items"].([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}

func eaList(v any) []map[string]any {
	out := []map[string]any{}
	if v == nil {
		return out
	}
	for _, it := range v.([]any) {
		out = append(out, it.(map[string]any))
	}
	return out
}
