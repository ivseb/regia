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
		// Una story di un'altra applicazione: esiste, ma non è affidata al fornitore.
		other := e.admin.do("POST", "/api/v1/work/spaces/"+space+"/items", map[string]any{"type": "story", "title": "Home del portale"}, http.StatusCreated)["key"].(string)
		e.admin.do("POST", "/api/v1/elements/"+other+"/links", map[string]any{"type": "relates", "direction": "out", "target": appKey["WEB"]}, http.StatusCreated)

		const portal = "/api/v1/supplier-portal/work"
		list := cList(dev.do("GET", portal, nil, http.StatusOK)["items"])
		if len(list) != 2 {
			t.Fatalf("lavoro dell'applicazione affidata: %v", list)
		}
		for _, it := range list {
			if cObj(it)["application_key"] != appKey["MOB"] || cObj(it)["key"] == other {
				t.Errorf("riga fuori perimetro: %v", it)
			}
		}
		el := dev.do("GET", portal+"/"+story, nil, http.StatusOK)
		if el["title"] != "Impronta digitale" || el["application_key"] != appKey["MOB"] {
			t.Fatalf("story: %v", el)
		}
		up := dev.do("PATCH", portal+"/"+story, map[string]any{"version": el["version"], "title": "Impronta digitale v2", "body_text": "Con il lettore del telefono"}, http.StatusOK)
		if up["title"] != "Impronta digitale v2" || up["body_text"] != "Con il lettore del telefono" {
			t.Fatalf("story modificata: %v", up)
		}
		if tr := cList(up["transitions"]); len(tr) > 0 {
			dev.do("POST", portal+"/"+story+"/transition", map[string]any{"to": cObj(tr[0])["to"], "comment": "Preso in carico dal fornitore"}, http.StatusOK)
		}
		dev.do("GET", portal+"/"+defect, nil, http.StatusOK)
		df := dev.do("PATCH", portal+"/"+defect, map[string]any{"version": dev.do("GET", portal+"/"+defect, nil, http.StatusOK)["version"], "title": "Crash all'avvio su Android"}, http.StatusOK)
		if df["title"] != "Crash all'avvio su Android" {
			t.Fatalf("difetto modificato: %v", df)
		}
		made := dev.do("POST", portal, map[string]any{"application": appKey["MOB"], "title": "Nuovo difetto"}, http.StatusCreated)
		if made["type"] != "bug" || made["application_key"] != appKey["MOB"] {
			t.Fatalf("difetto creato: %v", made)
		}
		// Quello che non è affidato non si legge, non si modifica e non si crea: 404 come se non esistesse.
		for _, c := range []struct {
			method, path string
			body         map[string]any
		}{
			{"GET", portal + "/" + other, nil},
			{"PATCH", portal + "/" + other, map[string]any{"version": 1, "title": "x"}},
			{"POST", portal + "/" + other + "/transition", map[string]any{"to": "done"}},
			{"POST", portal, map[string]any{"application": appKey["WEB"], "title": "Altro difetto"}},
		} {
			dev.do(c.method, c.path, c.body, http.StatusNotFound)
		}
		// Una story riservata, anche se collegata ad App Mobile, resta fuori dal portale.
		secret := item("story", "Accordo riservato")
		secretID := e.admin.do("GET", "/api/v1/elements/"+secret, nil, http.StatusOK)["element"].(map[string]any)["id"].(string)
		e.admin.do("PUT", "/api/v1/elements/"+secretID+"/confidential", map[string]any{"on": true}, http.StatusOK)
		dev.do("GET", portal+"/"+secret, nil, http.StatusNotFound)
		for _, it := range cList(dev.do("GET", portal, nil, http.StatusOK)["items"]) {
			if cObj(it)["key"] == secret {
				t.Fatal("la story riservata compare nell'elenco del fornitore")
			}
		}
		// Le rotte generiche del lavoro restano chiuse.
		for _, p := range []string{"/api/v1/elements/" + story, "/api/v1/elements?q=impronta"} {
			if status, code := rawCall(t, dev, http.MethodGet, p); status != http.StatusNotFound || code != "perimeter.outside" {
				t.Errorf("GET %s: %d %s", p, status, code)
			}
		}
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
	if list := cList(dev.do("GET", "/api/v1/supplier-portal/work", nil, http.StatusOK)["items"]); len(list) != 0 {
		t.Fatalf("lavoro dopo la scadenza: %v", list)
	}
	dev.do("GET", "/api/v1/supplier-portal/work/"+story, nil, http.StatusNotFound)
	dev.do("PATCH", "/api/v1/supplier-portal/work/"+story, map[string]any{"version": 1, "title": "x"}, http.StatusNotFound)
	dev.do("POST", "/api/v1/supplier-portal/work", map[string]any{"application": appKey["MOB"], "title": "Tardivo"}, http.StatusNotFound)
}
