//go:build devtools

package itest

import (
	"net/http"
	"strings"
	"testing"
)

const externalsPath = "/api/v1/external-services"

// TestExternalServices segue un servizio che non è nostro da quando una pipeline lo trova a quando non c'è più.
func TestExternalServices(t *testing.T) {
	p := newPostureEnv(t)
	for _, s := range []struct {
		name string
		run  func(*testing.T)
	}{
		{"trovato da una pipeline", p.externalFound}, {"descritto e chiesto", p.externalAsked}, {"contratto dal registro", p.externalDeal},
		{"tolto, rivisto, confermato", p.externalRetired}, {"doppioni e indirizzi nostri", p.externalMerge},
		{"chi guida un team", p.externalLead}, {"chiave della pipeline", p.externalKey}, {"moduli spenti", p.externalModules},
	} {
		if !t.Run(s.name, func(t *testing.T) { p.e.retarget(t); s.run(t) }) {
			return
		}
	}
	p.externalHidden(t)
}

// external è un servizio per nome; nil se chi guarda non lo vede.
func external(u *user, name string) map[string]any {
	u.t.Helper()
	for _, x := range postureList(u.do("GET", externalsPath, nil, http.StatusOK), "items") {
		if x["name"] == name {
			return x
		}
	}
	return nil
}

func (p *postureEnv) wantExternal(t *testing.T, name, state string, gaps ...string) map[string]any {
	t.Helper()
	x := external(p.e.a.dso, name)
	if x == nil {
		t.Fatalf("%s non c'è", name)
	}
	var got []string
	for _, g := range postureList(x, "gaps") {
		if g["accepted"] == false {
			got = append(got, g["code"].(string))
		}
	}
	if x["state"] != state || strings.Join(got, " ") != strings.Join(gaps, " ") {
		t.Fatalf("%s: %v %v, atteso %s %v", name, x["state"], got, state, gaps)
	}
	return x
}

// sends manda gli indirizzi trovati in un ambiente del servizio web, sempre con l'elenco completo.
func (p *postureEnv) sends(t *testing.T, env string, status int, addresses ...string) map[string]any {
	t.Helper()
	items := []any{}
	for _, a := range addresses {
		items = append(items, map[string]any{"address": a})
	}
	return p.e.a.writeCli.do("POST", "/api/v1/devsecops/external-services", map[string]any{"format": "regia.devsecops/v1", "service": p.webService(),
		"environment": env, "complete": true, "items": items}, status)
}

func (p *postureEnv) externalFound(t *testing.T) {
	p.sends(t, "prod", http.StatusAccepted, "https://login.vendor.example.com/authorize?user=ada", "10.0.0.4", "db.internal")
	if external(p.e.a.dso, "login.vendor.example.com") == nil {
		t.Fatal("un indirizzo sconosciuto entra nel censimento")
	}
	x := p.wantExternal(t, "login.vendor.example.com", "new")
	uses := postureList(x, "uses")
	if len(uses) != 1 || uses[0]["id"] != p.webApp || uses[0]["found"] != true || uses[0]["environments"].([]any)[0] != "prod" || uses[0]["area"] == "" {
		t.Errorf("chi lo usa e dove: %v", uses)
	}
	if n := len(postureList(p.e.a.dso.do("GET", externalsPath, nil, http.StatusOK), "items")); n != 1 {
		t.Errorf("numeri e nomi interni non sono servizi esterni: %d", n)
	}
	// Lo stesso elenco non cambia niente e non crea doppioni, neanche con un nome sotto quello conosciuto.
	p.sends(t, "prod", http.StatusOK, "eu.login.vendor.example.com")
	p.wantExternal(t, "login.vendor.example.com", "new")
	p.e.a.writeCli.do("POST", "/api/v1/devsecops/external-services", map[string]any{"format": "regia.devsecops/v1", "service": p.webService(), "items": []any{}}, http.StatusUnprocessableEntity)
}

func (p *postureEnv) record(t *testing.T, u *user, id string, change map[string]any) {
	t.Helper()
	body := map[string]any{"name": "Accessi", "provider": "Vendor Inc.", "way": "call", "purpose": "Fa entrare i clienti", "data_level": "personal", "data": "email",
		"region": "eu", "agreement": "terms", "addresses": []string{"login.vendor.example.com"}}
	for k, v := range change {
		body[k] = v
	}
	u.do("PATCH", externalsPath+"/"+id, body, http.StatusOK)
}

func (p *postureEnv) externalAsked(t *testing.T) {
	a := p.e.a
	id := external(a.dso, "login.vendor.example.com")["id"].(string)
	steps := externalsPath + "/" + id + "/steps"
	a.viewer.doRaw("POST", steps, map[string]any{"step": "ask", "to": a.ed.member}).expect(t, http.StatusForbidden)
	a.dso.do("POST", steps, map[string]any{"step": "ask", "to": a.ed.member, "note": "Lo conosci tu?"}, http.StatusOK)
	if p.notices("asked") != "1" {
		t.Error("chi deve completarlo riceve un avviso")
	}
	mine := external(a.ed, "login.vendor.example.com")
	if mine == nil || mine["edits"] != true || mine["yours"] != true || mine["ask"].(map[string]any)["to_you"] != true {
		t.Fatalf("la persona a cui è chiesto lo può descrivere: %v", mine)
	}
	a.ed.doRaw("POST", steps, map[string]any{"step": "ask", "to": a.dso.member}).expect(t, http.StatusForbidden)
	p.record(t, a.ed, id, map[string]any{"region": ""})
	if x := p.wantExternal(t, "Accessi", "fix", "owner", "region"); x["ask"].(map[string]any)["settled_at"] != nil {
		t.Error("manca ancora qualcosa: la richiesta resta aperta")
	}
	p.record(t, a.ed, id, map[string]any{"owner_id": a.rm.member, "region": "outside"})
	p.wantExternal(t, "Accessi", "fix", "outside")
	a.dso.doRaw("POST", steps, map[string]any{"step": "accept"}).expect(t, http.StatusUnprocessableEntity)
	a.ed.doRaw("POST", steps, map[string]any{"step": "accept", "note": "Sì"}).expect(t, http.StatusForbidden)
	a.admin.do("POST", steps, map[string]any{"step": "accept", "note": "Clausole standard firmate"}, http.StatusOK)
	x := p.wantExternal(t, "Accessi", "ok")
	if x["ask"].(map[string]any)["settled_at"] == nil || p.notices("settled") != "1" {
		t.Errorf("a posto: la richiesta si chiude e chi l'ha fatta lo sa: %v", x["ask"])
	}
	// Chiusa la richiesta, chi l'aveva non lo cambia più.
	a.ed.doRaw("PATCH", externalsPath+"/"+id, map[string]any{"name": "Altro", "way": "call"}).expect(t, http.StatusForbidden)
}

func (p *postureEnv) externalDeal(t *testing.T) {
	a := p.e.a
	provider := p.one("with e as (insert into elements (tenant_id, id, space_id, type_id, number, title, state_id, created_by, updated_by) select tenant_id, gen_random_uuid(), space_id, type_id, 9001, 'Vendor Inc.', state_id, created_by, updated_by from elements where tenant_id = $1 and id = '" + p.webApp + "' returning id, tenant_id), x as (insert into ext_ict_provider (tenant_id, element_id, legal_name) select tenant_id, id, 'Vendor Inc.' from e) select id::text from e")
	p.exec(t, "insert into ict_contracts (tenant_id, provider_element_id, reference, end_date) values ($1, '"+provider+"', 'C-1', current_date + 20)")
	id := external(a.dso, "Accessi")["id"].(string)
	a.admin.doRaw("PATCH", externalsPath+"/"+id, map[string]any{"name": "Accessi", "way": "call", "provider_id": p.webApp}).expect(t, http.StatusUnprocessableEntity)
	p.record(t, a.admin, id, map[string]any{"owner_id": a.rm.member, "region": "eu", "provider_id": provider})
	p.wantExternal(t, "Accessi", "fix", "expiring")
	deal := external(a.admin, "Accessi")["agreement"].(map[string]any)
	if deal["from_registry"] != true || deal["until"] == "" || deal["provider"] != "Vendor Inc." || deal["contracts"] != float64(1) {
		t.Errorf("il contratto si legge dal registro: %v", deal)
	}
	// Il collegamento resta quando chi non legge il registro cambia altro.
	p.record(t, a.dso, id, map[string]any{"owner_id": a.rm.member})
	if got := external(a.admin, "Accessi")["agreement"].(map[string]any)["provider_id"]; got != provider {
		t.Errorf("collegamento perso: %v", got)
	}
	p.exec(t, "update ict_contracts set auto_renewal = true where tenant_id = $1 and provider_element_id = '"+provider+"'")
	p.wantExternal(t, "Accessi", "ok")
}

func (p *postureEnv) externalRetired(t *testing.T) {
	a := p.e.a
	id := external(a.dso, "Accessi")["id"].(string)
	steps := externalsPath + "/" + id + "/steps"
	a.dso.do("POST", steps, map[string]any{"step": "retire", "note": "Passiamo al nostro"}, http.StatusOK)
	if x := p.wantExternal(t, "Accessi", "retired"); x["still_found"] != true || x["gone_at"] != nil {
		t.Errorf("tolto a parole: aspetta il prossimo controllo: %v", x)
	}
	p.exec(t, "update external_services set status_at = status_at - interval '1 hour' where tenant_id = $1")
	p.sends(t, "prod", http.StatusOK, "login.vendor.example.com")
	p.wantExternal(t, "Accessi", "fix", "back")
	p.sends(t, "prod", http.StatusAccepted)
	if x := p.wantExternal(t, "Accessi", "retired"); x["still_found"] != false || x["gone_at"] == nil {
		t.Errorf("il controllo conferma che non c'è più: %v", x)
	}
	a.dso.do("POST", steps, map[string]any{"step": "restore"}, http.StatusOK)
	p.wantExternal(t, "Accessi", "fix", "unused")
}

func (p *postureEnv) externalMerge(t *testing.T) {
	a := p.e.a
	p.sends(t, "test", http.StatusAccepted, "pay.other.example.com", "static.acme.example.com")
	keep, other, ours := external(a.dso, "Accessi")["id"].(string), external(a.dso, "pay.other.example.com")["id"].(string), external(a.dso, "static.acme.example.com")["id"].(string)
	a.dso.doRaw("POST", externalsPath+"/"+other+"/steps", map[string]any{"step": "merge", "into": other}).expect(t, http.StatusUnprocessableEntity)
	a.dso.do("POST", externalsPath+"/"+other+"/steps", map[string]any{"step": "merge", "into": keep}, http.StatusOK)
	if x := p.wantExternal(t, "Accessi", "ok"); len(x["addresses"].([]any)) != 2 || len(postureList(x, "uses")) != 1 || external(a.dso, "pay.other.example.com") != nil {
		t.Errorf("il doppione porta con sé indirizzi e applicazioni: %v", x)
	}
	a.dso.doRaw("PATCH", externalsPath+"/"+ours, map[string]any{"name": "Copia", "way": "call", "addresses": []string{"pay.other.example.com"}}).expect(t, http.StatusUnprocessableEntity)
	a.dso.do("POST", externalsPath+"/"+ours+"/steps", map[string]any{"step": "ours"}, http.StatusOK)
	p.wantExternal(t, "static.acme.example.com", "ours")
	// Da qui in poi quell'indirizzo, e ciò che ci sta sotto, non si segnala più.
	p.sends(t, "test", http.StatusAccepted, "pay.other.example.com", "cdn.static.acme.example.com")
	if external(a.dso, "cdn.static.acme.example.com") != nil {
		t.Error("un indirizzo nostro è tornato fra quelli da censire")
	}
	p.wantExternal(t, "Accessi", "ok")
}

func (p *postureEnv) externalLead(t *testing.T) {
	a := p.e.a
	body := map[string]any{"name": "Mappe", "way": "page", "data_level": "none", "applications": []string{p.webApp}}
	a.viewer.doRaw("POST", externalsPath, body).expect(t, http.StatusForbidden)
	a.outsider.doRaw("POST", externalsPath, map[string]any{"name": "Mappe", "way": "page"}).expect(t, http.StatusUnprocessableEntity)
	a.outsider.doRaw("POST", externalsPath, map[string]any{"name": "Mappe", "way": "page", "applications": []string{p.appID}}).expect(t, http.StatusForbidden)
	id := a.outsider.do("POST", externalsPath, body, http.StatusCreated)["id"].(string)
	p.wantExternal(t, "Mappe", "fix", "owner")
	list := a.outsider.do("GET", externalsPath, nil, http.StatusOK)
	if list["manages"] != false || list["adds"] != true {
		t.Errorf("chi guida un team aggiunge, non gestisce: %v", list)
	}
	for _, x := range postureList(list, "items") {
		if x["yours"] != true {
			t.Errorf("senza leggere il catalogo si vede solo ciò che riguarda le proprie applicazioni: %v", x["name"])
		}
	}
	// Lo usano solo le sue applicazioni e nessuno ne risponde: lo descrive senza chiedere.
	a.outsider.do("PATCH", externalsPath+"/"+id, map[string]any{"name": "Mappe", "way": "page", "data_level": "none", "purpose": "Mostra le sedi"}, http.StatusOK)
	a.dso.do("PUT", externalsPath+"/"+id+"/uses/"+p.appID, nil, http.StatusOK)
	a.outsider.doRaw("PATCH", externalsPath+"/"+id, map[string]any{"name": "Altro", "way": "page"}).expect(t, http.StatusForbidden)
	use := externalsPath + "/" + id + "/uses/"
	a.outsider.do("DELETE", use+p.webApp, nil, http.StatusOK)
	a.dso.do("PUT", use+p.appID, nil, http.StatusOK)
	p.wantExternal(t, "Mappe", "fix", "owner")
	if one := postureList(a.dso.do("GET", externalsPath+"?application="+p.appID, nil, http.StatusOK), "items"); len(one) != 1 || one[0]["name"] != "Mappe" {
		t.Errorf("i servizi di un'applicazione: %v", one)
	}
	if adds := a.outsider.do("GET", externalsPath+"?application="+p.appID, nil, http.StatusOK)["adds"]; adds != false {
		t.Error("nella scheda di un'applicazione di altri non si aggiunge niente")
	}
	if other := p.e.b.dso.doRaw("GET", externalsPath, nil).body; strings.Contains(other, "Mappe") {
		t.Error("un'altra organizzazione vede il servizio")
	}
}

func (p *postureEnv) externalKey(t *testing.T) {
	_, secret := p.newKey(t)
	p.pipeline(t, secret).do("POST", "/api/v1/devsecops/external-services", map[string]any{"format": "regia.devsecops/v1", "service": map[string]any{"name": p.webSvc},
		"items": []any{map[string]any{"address": "stats.vendor.example.com", "name": "Statistiche", "way": "page"}}}, http.StatusAccepted)
	x := p.wantExternal(t, "Statistiche", "new")
	if x["way"] != "page" || len(postureList(x, "uses")[0]["environments"].([]any)) != 1 {
		t.Errorf("trovato nella build, quindi senza un ambiente: %v", x)
	}
}

// externalModules: serve ad Architettura e a DevSecOps, e resta finché una delle due è accesa.
func (p *postureEnv) externalModules(t *testing.T) {
	admin := p.e.a.admin
	modules := func(architecture, devsecops, grc bool) {
		admin.do("PUT", "/api/v1/tenant/modules", map[string]any{"modules": map[string]bool{"architecture": architecture, "devsecops": devsecops, "grc": grc}}, http.StatusOK)
	}
	modules(false, true, false)
	if deal := external(admin, "Accessi")["agreement"].(map[string]any); deal["provider_id"] != "" || deal["kind"] != "terms" {
		t.Errorf("senza il registro dei fornitori vale l'accordo scritto qui: %v", deal)
	}
	modules(true, false, true)
	external(admin, "Accessi")
	p.e.a.writeCli.doRaw("POST", "/api/v1/devsecops/external-services", map[string]any{}).expect(t, http.StatusNotFound)
	modules(false, false, true)
	admin.doRaw("GET", externalsPath, nil).expect(t, http.StatusNotFound)
	modules(true, true, true)
}

// externalHidden: di un'applicazione riservata non si legge il nome, ma si sa che il servizio qualcuno lo usa; ciò che una
// pipeline ha trovato solo lì non si vede affatto.
func (p *postureEnv) externalHidden(t *testing.T) {
	t.Helper()
	p.hide(t)
	t.Run("applicazione riservata", func(t *testing.T) {
		p.e.retarget(t)
		body := p.e.a.dso.doRaw("GET", externalsPath, nil).body
		if strings.Contains(body, p.appID) {
			t.Error("il censimento mostra un'applicazione riservata")
		}
		if x := p.wantExternal(t, "Mappe", "fix", "owner"); x["hidden"] != true || len(postureList(x, "uses")) != 0 {
			t.Errorf("si sa solo che lo usa qualcuno: %v", x)
		}
		p.exec(t, "with x as (insert into external_services (tenant_id, name) values ($1, 'solo-riservata') returning id) insert into external_service_sightings (tenant_id, external_service_id, service_id) select $1, x.id, s.id from x, services s where s.tenant_id = $1 and s.application_element_id = '"+p.appID+"' limit 1")
		if external(p.e.a.dso, "solo-riservata") != nil {
			t.Error("si vede un servizio trovato solo in un'applicazione riservata")
		}
		if external(p.e.a.rm, "solo-riservata") == nil {
			t.Error("chi vede l'applicazione lo deve vedere")
		}
	})
}
