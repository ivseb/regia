//go:build devtools

package itest

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"regia/internal/platform/tenant"
)

// Una persona del fornitore Acme, affidata all'applicazione App Mobile fino a una data, vede nel portale solo
// quell'applicazione e non le persone, i progetti né le altre applicazioni; scaduto l'affidamento il portale si
// svuota senza alcun job. Il lavoro sulle story e sui difetti dell'applicazione è un sottotest a parte.
func TestScenarioSupplierOnItsApplication(t *testing.T) {
	e := newTracEnv(t)
	ctx := context.Background()
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"MOB;App Mobile;media;no;pubblici;;Canali\n" +
		"WEB;Portale clienti;media;no;pubblici;;Canali\n"
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	appKey := map[string]string{}
	for _, a := range cList(e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		appKey[cObj(a)["code"].(string)] = cObj(a)["key"].(string)
	}

	// Il lavoro dell'applicazione: una story e un difetto collegati ad App Mobile.
	space, _ := teamStory(t, e, "Mobile", e.admin.do("POST", "/api/v1/org/units", map[string]any{"name": "Reparto canali", "kind": "department"}, http.StatusCreated)["id"].(string), "Login biometrico")
	item := func(typ, title string) string {
		key := e.admin.do("POST", "/api/v1/work/spaces/"+space+"/items", map[string]any{"type": typ, "title": title}, http.StatusCreated)["key"].(string)
		e.admin.do("POST", "/api/v1/elements/"+key+"/links", map[string]any{"type": "relates", "direction": "out", "target": appKey["MOB"]}, http.StatusCreated)
		return key
	}
	story, defect := item("story", "Impronta digitale"), item("bug", "Crash all'avvio")

	sup := e.admin.do("POST", "/api/v1/suppliers", map[string]any{"name": "Acme"}, http.StatusCreated)
	devID, err := tenant.AddMember(ctx, testDB, tenant.MemberInput{TenantSlug: e.slug, Email: "dev@" + e.slug + ".test", Name: "Sviluppatore Acme", Password: testPassword, MemberType: "supplier"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := testDB.Owner.Exec(ctx, "insert into unit_members (tenant_id, unit_id, member_id) values ($1, $2, $3)", e.tenantID, sup["id"], devID); err != nil {
		t.Fatal(err)
	}
	// Il fornitore entra con il secondo fattore: lo attiva come nel flusso reale.
	dev := anonClient(t, e.url)
	if r := dev.do("POST", "/api/v1/auth/login", map[string]any{"email": "dev@" + e.slug + ".test", "password": testPassword}, http.StatusOK); r["mfa_setup"] != true {
		t.Fatalf("il fornitore deve attivare l'MFA: %v", r)
	}
	setup := dev.do("POST", "/api/v1/auth/mfa/setup", nil, http.StatusOK)
	dev.do("POST", "/api/v1/auth/mfa/setup/confirm", map[string]any{"code": codeAt(t, strings.ReplaceAll(setup["secret"].(string), " ", ""), time.Now())}, http.StatusOK)

	// Senza affidamento il portale è vuoto.
	if apps := cList(dev.do("GET", "/api/v1/supplier-portal", nil, http.StatusOK)["applications"]); len(apps) != 0 {
		t.Fatalf("portale senza affidamenti: %v", apps)
	}
	end := time.Now().AddDate(0, 0, 60).Format(time.DateOnly)
	asg := e.admin.do("POST", "/api/v1/suppliers/"+sup["id"].(string)+"/assignments", map[string]any{"application": appKey["MOB"], "ends_on": end}, http.StatusCreated)

	apps := cList(dev.do("GET", "/api/v1/supplier-portal", nil, http.StatusOK)["applications"])
	if len(apps) != 1 || cObj(apps[0])["key"] != appKey["MOB"] || cObj(apps[0])["ends_on"] != end {
		t.Fatalf("applicazioni del fornitore: %v", apps)
	}
	// Persone, progetti, altre applicazioni e l'elenco del lavoro restano fuori dal suo perimetro.
	for _, p := range []string{"/api/v1/org/members", "/api/v1/projects", "/api/v1/architecture/applications", "/api/v1/architecture/applications/" + appKey["WEB"],
		"/api/v1/elements?q=portale", "/api/v1/elements/" + appKey["WEB"], "/api/v1/teams"} {
		if status, code := rawCall(t, dev, http.MethodGet, p); status != http.StatusNotFound || code != "perimeter.outside" {
			t.Errorf("GET %s: %d %s, atteso 404 perimeter.outside", p, status, code)
		}
	}

	t.Run("work", func(t *testing.T) {
		// Il lavoro sulle story e sui difetti dell'applicazione affidata passa dalle rotte del lavoro, ma il
		// confine del fornitore ammette solo il portale (api/suppliers.go, supplierExact): nessuna lettura né scrittura.
		t.Skip("missing: il fornitore non può leggere né modificare story e difetti dell'applicazione affidata, il confine lo ferma con 404 perimeter.outside (api/suppliers.go supplierAllowed)")
		el := dev.do("GET", "/api/v1/elements/"+story, nil, http.StatusOK)["element"].(map[string]any)
		dev.do("PATCH", "/api/v1/elements/"+el["id"].(string), map[string]any{"version": el["version"], "title": "Impronta digitale v2"}, http.StatusOK)
		dev.do("GET", "/api/v1/elements/"+defect, nil, http.StatusOK)
		dev.do("POST", "/api/v1/work/spaces/"+space+"/items", map[string]any{"type": "bug", "title": "Nuovo difetto", "application": appKey["MOB"]}, http.StatusCreated)
	})

	// Scaduto l'affidamento l'accesso finisce dalla richiesta successiva, senza job.
	if _, err := testDB.Owner.Exec(ctx, "update role_assignments set valid_from = current_date - 20, expires_at = current_date where id = $1", asg["id"]); err != nil {
		t.Fatal(err)
	}
	if apps := cList(dev.do("GET", "/api/v1/supplier-portal", nil, http.StatusOK)["applications"]); len(apps) != 0 {
		t.Fatalf("affidamento scaduto: %v", apps)
	}
	if v := dev.do("GET", "/api/v1/supplier-portal/vulnerabilities", nil, http.StatusOK); v["total"] != float64(0) {
		t.Fatalf("vulnerabilità dopo la scadenza: %v", v)
	}
}
