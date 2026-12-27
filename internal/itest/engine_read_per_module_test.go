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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Lettura per modulo (rbac/reads.go, engine/type_reads.go): rischi, incidenti, fornitori con i contratti e
// vulnerabilità non si leggono più con il solo element.read. La prova fissa, ruolo per ruolo, chi legge che cosa
// secondo la tabella approvata: registri, schede, ricerca, viste salvate, esportazioni, cruscotto, collegati in
// breve. Chi è coinvolto in un elemento lo legge comunque; l'amministratore legge tutto.
func TestReadByModule(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("lpm-"+time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Letture", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision}); err != nil {
		t.Fatal(err)
	}
	roles := map[string]string{"lettore": "viewer", "titolare": "viewer", "dev": "editor", "finanza": "finance", "revisore": "auditor",
		"rm": "risk_manager", "im": "incident_manager", "sicurezza": "security_ops", "rilasci": "release_manager", "portafoglio": "portfolio_manager"}
	for name, role := range roles {
		in := tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: []string{role}}
		if role == "risk_manager" {
			in.Groups = []string{"Risk management"}
		}
		if role == "incident_manager" {
			in.Groups = []string{"Incident management"}
		}
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "richiedente@" + slug + ".test", Name: "richiedente",
		Password: testPassword, MemberType: "requester", Roles: []string{"requester"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	wk := work.Register(eng)
	rk := risk.Register(eng, ap)
	dso := devsecops.Register(eng, nil)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Work: wk, Risk: rk, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	u := map[string]*user{"admin": login(t, srv.URL, "admin@"+slug+".test", testPassword)}
	for name := range roles {
		u[name] = login(t, srv.URL, name+"@"+slug+".test", testPassword)
	}
	admin := u["admin"]
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	keys := func(items []any) []string {
		out := []string{}
		for _, it := range items {
			k, _ := obj(it)["key"].(string)
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}

	// --- I permessi che ogni ruolo predefinito porta, dopo l'espansione.
	want := map[string][]string{ // risk.read, incident.read, provider.read, vuln.read
		"lettore": {}, "titolare": {},
		"dev":         {"incident.read", "vuln.read"},
		"finanza":     {"provider.read"},
		"portafoglio": {"risk.read"},
		"rilasci":     {"incident.read", "vuln.read"},
		"sicurezza":   {"incident.read", "risk.read", "vuln.read"},
		"revisore":    {"incident.read", "provider.read", "risk.read", "vuln.read"},
		"rm":          {"incident.read", "provider.read", "risk.read", "vuln.read"},
		"im":          {"incident.read", "provider.read", "risk.read", "vuln.read"},
	}
	for name, exp := range want {
		got := []string{}
		for _, p := range list(obj(u[name].do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["permissions"]) {
			if s := p.(string); slices.Contains([]string{"risk.read", "incident.read", "provider.read", "vuln.read"}, s) {
				got = append(got, s)
			}
		}
		slices.Sort(got)
		if !slices.Equal(got, exp) {
			t.Errorf("letture di %s (%s): trovate %v, attese %v", name, roles[name], got, exp)
		}
	}

	// --- Dati: un'applicazione, due rischi (uno con titolare), un fornitore con contratto, due incidenti (uno
	// segnalato dallo sviluppatore), due vulnerabilità (una assegnata al lettore).
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nPAG;Pagamenti;alta\n"}, http.StatusOK)
	var app map[string]any
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		if obj(a)["code"] == "PAG" {
			app = obj(a)
		}
	}
	appID := app["id"].(string)
	r1 := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Indisponibilità del gateway", "category": "Terze parti",
		"inherent_likelihood": 4, "inherent_impact": 4, "owner_id": u["titolare"].member, "targets": []string{appID}}, http.StatusCreated)["key"].(string)
	r2 := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Perdita di dati nel cloud", "category": "Cloud",
		"inherent_likelihood": 2, "inherent_impact": 5}, http.StatusCreated)["key"].(string)
	p1 := admin.do("POST", "/api/v1/ict/providers", map[string]any{"name": "Nuvola Calcolo", "country": "IT", "applications": []string{appID}}, http.StatusCreated)["key"].(string)
	admin.do("POST", "/api/v1/ict/providers/"+p1+"/contracts", map[string]any{"reference": "C-2026-01", "service_type": "Calcolo", "start_date": "2026-01-01", "end_date": "2027-12-31"}, http.StatusCreated)
	i1 := u["dev"].do("POST", "/api/v1/incidents", map[string]any{"title": "Pagamenti non disponibili", "impacted": []string{appID}}, http.StatusCreated)["key"].(string)
	i2 := admin.do("POST", "/api/v1/incidents", map[string]any{"title": "Rallentamento della reportistica"}, http.StatusCreated)["key"].(string)
	const V = "/api/v1/devsecops/vuln"
	v1 := admin.do("POST", V+"/manual", map[string]any{"application": "PAG", "kind": "pentest", "severity": "critical", "reference": "PT-1", "title": "Accesso senza autenticazione"}, http.StatusCreated)["id"].(string)
	v2 := admin.do("POST", V+"/manual", map[string]any{"application": "PAG", "kind": "audit", "severity": "low", "reference": "AU-1", "title": "Registro incompleto"}, http.StatusCreated)["id"].(string)
	admin.do("POST", V+"/bulk", map[string]any{"ids": []string{v1}, "action": "assign", "assignee": u["lettore"].member}, http.StatusOK)

	reads := func(name, perm string) bool { return name == "admin" || slices.Contains(want[name], perm) }
	names := append([]string{"admin"}, slices.Sorted(func(yield func(string) bool) {
		for n := range roles {
			if !yield(n) {
				return
			}
		}
	})...)

	for _, name := range names {
		who := u[name]
		assertChannel(t, u["admin"], r1, who, "riskCSV", reads(name, "risk.read"))
		// Rischi: il registro a chi li legge; agli altri solo quelli in cui sono coinvolti, e la scheda degli altri
		// dice quale permesso serve. Esportazione e cruscotto solo con la lettura.
		reg := who.do("GET", "/api/v1/risks", nil, http.StatusOK)
		switch got := keys(list(reg["items"])); {
		case reads(name, "risk.read"):
			if !slices.Equal(got, []string{r1, r2}) || reg["partial"] == true {
				t.Errorf("%s: registro dei rischi intero atteso, trovato %v (partial %v)", name, got, reg["partial"])
			}
			who.do("GET", "/api/v1/risks/"+r2, nil, http.StatusOK)
			who.raw("/api/v1/risks.csv", http.StatusOK)
		case name == "titolare":
			if !slices.Equal(got, []string{r1}) || reg["partial"] != true {
				t.Errorf("titolare: vede solo il rischio di cui è titolare, trovato %v (partial %v)", got, reg["partial"])
			}
			who.do("GET", "/api/v1/risks/"+r1, nil, http.StatusOK)
			who.do("GET", "/api/v1/elements/"+r1, nil, http.StatusOK)
		default:
			if len(got) != 0 || reg["partial"] != true {
				t.Errorf("%s: nessun rischio atteso, trovati %v (partial %v)", name, got, reg["partial"])
			}
		}
		if !reads(name, "risk.read") {
			if r := who.doRaw("GET", "/api/v1/risks/"+r2, nil); r.status != http.StatusForbidden || !strings.Contains(r.body, "risk.read") {
				t.Errorf("%s: la scheda di un rischio altrui deve dire il permesso che serve, trovato %d %s", name, r.status, r.body)
			}
			if r := who.doRaw("GET", "/api/v1/elements/"+r2, nil); r.status != http.StatusForbidden || !strings.Contains(r.body, "element.read_denied.risk") {
				t.Errorf("%s: l'elemento rischio altrui: %d %s", name, r.status, r.body)
			}
			if r := who.doRaw("GET", "/api/v1/risks.csv", nil); r.status != http.StatusForbidden {
				t.Errorf("%s: l'esportazione del registro dei rischi è di chi li legge, trovato %d", name, r.status)
			}
		}
		// La ricerca e ⌘K non trovano ciò che non si legge.
		found := keys(list(who.do("GET", "/api/v1/elements?q="+strings.ReplaceAll("tipo: risk", " ", "%20"), nil, http.StatusOK)["items"]))
		switch {
		case reads(name, "risk.read") && !slices.Equal(found, []string{r1, r2}),
			name == "titolare" && !slices.Equal(found, []string{r1}),
			!reads(name, "risk.read") && name != "titolare" && len(found) != 0:
			t.Errorf("%s: la ricerca dei rischi trova %v", name, found)
		}

		// Incidenti: come i rischi; chi lo ha segnalato lo rivede.
		incs := keys(list(who.do("GET", "/api/v1/incidents", nil, http.StatusOK)["items"]))
		switch {
		case reads(name, "incident.read"):
			if !slices.Equal(incs, []string{i1, i2}) {
				t.Errorf("%s: tutti gli incidenti attesi, trovati %v", name, incs)
			}
			who.do("GET", "/api/v1/incidents/"+i2, nil, http.StatusOK)
		default:
			if len(incs) != 0 {
				t.Errorf("%s: nessun incidente atteso, trovati %v", name, incs)
			}
			if r := who.doRaw("GET", "/api/v1/incidents/"+i2, nil); r.status != http.StatusForbidden || !strings.Contains(r.body, "incident.read") {
				t.Errorf("%s: la scheda dell'incidente: %d %s", name, r.status, r.body)
			}
		}
		if r := who.doRaw("GET", "/api/v1/regulatory-notifications", nil); (r.status == http.StatusOK) != reads(name, "incident.read") {
			t.Errorf("%s: le notifiche normative sono di chi legge gli incidenti, trovato %d", name, r.status)
		}

		// Fornitori e contratti: dati contrattuali solo con la lettura; agli altri del fornitore resta il nome.
		provs := list(who.do("GET", "/api/v1/ict/providers", nil, http.StatusOK)["items"])
		if len(provs) != 1 {
			t.Fatalf("%s: il nome del fornitore resta a tutti, trovati %v", name, provs)
		}
		if full := obj(provs[0])["country"] != nil && obj(provs[0])["country"] != ""; full != reads(name, "provider.read") {
			t.Errorf("%s: i dati del fornitore nell'elenco: %v", name, provs[0])
		}
		for _, path := range []string{"/api/v1/ict/providers/" + p1, "/api/v1/ict/contracts", "/api/v1/ict/register.csv"} {
			if r := who.doRaw("GET", path, nil); (r.status == http.StatusOK) != reads(name, "provider.read") {
				t.Errorf("%s: %s risponde %d", name, path, r.status)
			}
		}

		// Cruscotto dei rischi: ogni riquadro solo con la lettura del suo modulo.
		if sees := obj(who.do("GET", "/api/v1/risk/dashboard", nil, http.StatusOK)["sees"]); sees["risks"] != reads(name, "risk.read") ||
			sees["incidents"] != reads(name, "incident.read") || sees["providers"] != reads(name, "provider.read") {
			t.Errorf("%s: riquadri del cruscotto: %v", name, sees)
		}

		// Vulnerabilità: elenco e cruscotto con la lettura; agli altri solo quelle assegnate a loro.
		items := list(who.do("GET", V+"/items?limit=50", nil, http.StatusOK)["items"])
		switch {
		case reads(name, "vuln.read"):
			if len(items) != 2 {
				t.Errorf("%s: due vulnerabilità attese, trovate %d", name, len(items))
			}
			who.do("GET", V+"/items/"+v2, nil, http.StatusOK)
			who.do("GET", V+"/dashboard", nil, http.StatusOK)
		case name == "lettore":
			if len(items) != 1 || obj(items[0])["id"] != v1 {
				t.Errorf("lettore: vede la vulnerabilità assegnata a lui, trovate %v", items)
			}
			who.do("GET", V+"/items/"+v1, nil, http.StatusOK)
		default:
			if len(items) != 0 {
				t.Errorf("%s: nessuna vulnerabilità attesa, trovate %d", name, len(items))
			}
		}
		if !reads(name, "vuln.read") {
			who.do("GET", V+"/items/"+v2, nil, http.StatusNotFound)
			for _, path := range []string{"/dashboard", "/exceptions", "/cves", "/remedies", "/statements"} {
				who.do("GET", V+path, nil, http.StatusForbidden)
			}
			// Gli interventi sono le stesse vulnerabilità viste per rimedio: il messaggio dice quale permesso serve.
			if r := who.doRaw("GET", "/api/v1/devsecops/interventions", nil); r.status != http.StatusForbidden || !strings.Contains(r.body, "Vedere le vulnerabilità") {
				t.Errorf("%s: gli interventi senza lettura delle vulnerabilità rispondono %d %s", name, r.status, r.body)
			}
		} else {
			who.do("GET", "/api/v1/devsecops/interventions", nil, http.StatusOK)
		}
		// La voce di menu «Rischi e incidenti» resta a chi ha rischi o incidenti suoi pur senza leggere i registri:
		// il titolare del rischio (un Lettore) e lo sviluppatore che ha segnalato l'incidente.
		if own := obj(who.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["own_risks"] == true; own != (name == "titolare" || name == "dev") {
			t.Errorf("%s: own_risks è %v", name, own)
		}
		// La scelta del rischio per un'eccezione: di chi legge i rischi e di chi le eccezioni le chiede o le gestisce.
		if r := who.doRaw("GET", V+"/risks", nil); (r.status == http.StatusOK) != (reads(name, "risk.read") || name == "sicurezza" || name == "dev") {
			t.Errorf("%s: la scelta dei rischi per le eccezioni risponde %d", name, r.status)
		}

		// Collegati in breve: dalla scheda dell'applicazione il rischio e il fornitore collegati si vedono con chiave
		// e titolo; chi non li legge li trova segnati «senza accesso».
		links := who.do("GET", "/api/v1/elements/"+appID+"/links", nil, http.StatusOK)
		seen := map[string]bool{}
		for _, l := range list(links["relations"]) {
			if k, _ := obj(l)["key"].(string); k == r1 || k == p1 || k == i1 {
				seen[k] = true
				typ, _ := obj(l)["type"].(string)
				perm := map[string]string{"risk": "risk.read", "ict_provider": "provider.read", "incident": "incident.read"}[typ]
				involved := name == "titolare" && k == r1 || name == "dev" && k == i1
				if denied := obj(l)["no_access"] == true; denied == (reads(name, perm) || involved) {
					t.Errorf("%s: il collegato %s (%s) ha no_access %v", name, k, typ, denied)
				}
				if obj(l)["title"] == "" {
					t.Errorf("%s: il collegato %s deve avere il titolo", name, k)
				}
			}
		}
		if !seen[r1] || !seen[p1] || !seen[i1] {
			t.Errorf("%s: i collegati in breve dell'applicazione: %v", name, seen)
		}
	}

	// --- Chi segnala un rischio lo rivede, anche senza leggere il registro.
	mine := u["dev"].do("POST", "/api/v1/risks", map[string]any{"title": "Certificato in scadenza"}, http.StatusCreated)["key"].(string)
	u["dev"].do("GET", "/api/v1/risks/"+mine, nil, http.StatusOK)
	if got := keys(list(u["dev"].do("GET", "/api/v1/risks", nil, http.StatusOK)["items"])); !slices.Equal(got, []string{mine}) {
		t.Errorf("chi segnala un rischio lo ritrova nel suo elenco, trovato %v", got)
	}
	if r := u["lettore"].doRaw("GET", "/api/v1/risks/"+mine, nil); r.status != http.StatusForbidden {
		t.Errorf("il rischio segnalato da un altro resta chiuso al lettore, trovato %d", r.status)
	}

	// --- Una vista salvata o una ricerca libera non aggirano la lettura: il lettore cerca per titolo e non trova.
	if got := list(u["lettore"].do("GET", "/api/v1/elements?q=gateway", nil, http.StatusOK)["items"]); len(got) != 0 {
		t.Errorf("la ricerca libera del lettore non deve trovare il rischio, trovato %v", got)
	}
	if got := list(u["portafoglio"].do("GET", "/api/v1/elements?q=gateway", nil, http.StatusOK)["items"]); len(got) != 1 {
		t.Errorf("chi legge i rischi trova il rischio per titolo, trovato %v", got)
	}

	// --- Il richiedente del portale non sfoglia i registri dell'organizzazione: dell'applicazione ha nome e codice,
	// le persone sono quelle delle sue richieste (o cercate per nome), il resto non fa parte del portale.
	rq := login(t, srv.URL, "richiedente@"+slug+".test", testPassword)
	apps := list(rq.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"])
	if len(apps) != 1 || obj(apps[0])["name"] != "Pagamenti" || obj(apps[0])["code"] != "PAG" || len(obj(apps[0])) > 4 {
		t.Errorf("richiedente: dell'applicazione solo nome e codice, trovato %v", apps)
	}
	for _, path := range []string{"/api/v1/architecture/assets", "/api/v1/process-map", "/api/v1/config-owners", "/api/v1/config-sensitive",
		"/api/v1/work/spaces", V + "/risks", V + "/dashboard"} {
		if r := rq.doRaw("GET", path, nil); r.status != http.StatusForbidden {
			t.Errorf("richiedente: %s risponde %d, atteso 403", path, r.status)
		}
	}
	people := func(q string) []string {
		out := []string{}
		for _, m := range list(rq.do("GET", "/api/v1/members"+q, nil, http.StatusOK)["items"]) {
			out = append(out, obj(m)["display_name"].(string))
		}
		slices.Sort(out)
		return out
	}
	if got := people(""); !slices.Equal(got, []string{"richiedente"}) {
		t.Errorf("richiedente: senza richieste vede solo sé stesso, trovato %v", got)
	}
	reqKey := u["dev"].do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo portale clienti"}, http.StatusCreated)["key"].(string)
	admin.do("PUT", "/api/v1/elements/"+reqKey+"/stakeholders/requester", map[string]any{"reason": "prova", "member_id": rq.member, "replace": true}, http.StatusOK)
	if got := people(""); !slices.Equal(got, []string{"dev", "richiedente"}) {
		t.Errorf("richiedente: vede le persone delle sue richieste, trovato %v", got)
	}
	if got := people("?q=finan"); !slices.Equal(got, []string{"finanza"}) {
		t.Errorf("richiedente: cerca una persona per nome, trovato %v", got)
	}
	if got := people("?q=f"); slices.Contains(got, "finanza") {
		t.Errorf("richiedente: una lettera sola non sfoglia l'elenco, trovato %v", got)
	}
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Pagamenti digitali"}, http.StatusCreated)
	if got := list(rq.do("GET", "/api/v1/teams", nil, http.StatusOK)["items"]); len(got) != 0 {
		t.Errorf("richiedente: l'elenco dei team non si sfoglia, trovato %v", got)
	}
	if got := list(rq.do("GET", "/api/v1/teams?q=pagam", nil, http.StatusOK)["items"]); len(got) != 1 || len(obj(got[0])) > 2 {
		t.Errorf("richiedente: del team cercato resta il nome, trovato %v", got)
	}
	if got := list(rq.do("GET", "/api/v1/groups", nil, http.StatusOK)["items"]); len(got) != 0 {
		t.Errorf("richiedente: l'elenco dei gruppi non si sfoglia, trovato %v", got)
	}
	rq.do("GET", "/api/v1/org/people", nil, http.StatusForbidden)
	// Chi lavora nell'organizzazione continua a leggere tutto questo.
	if got := list(u["lettore"].do("GET", "/api/v1/members", nil, http.StatusOK)["items"]); len(got) < 10 {
		t.Errorf("lettore: l'elenco delle persone resta intero, trovate %d", len(got))
	}
	u["lettore"].do("GET", "/api/v1/architecture/assets", nil, http.StatusOK)

	// --- Di un fornitore riservato non si legge nemmeno il nome.
	pid := obj(admin.do("GET", "/api/v1/elements/"+p1, nil, http.StatusOK)["element"])["id"].(string)
	admin.do("PUT", "/api/v1/elements/"+pid+"/confidential", map[string]any{"on": true, "members": []string{}}, http.StatusOK)
	if got := u["lettore"].doRaw("GET", "/api/v1/ict/providers", nil).body; strings.Contains(got, "Nuvola Calcolo") {
		t.Errorf("lettore: legge il nome di un fornitore riservato: %s", got)
	}

	// --- Un token limitato a element.read non legge i registri: l'ambito restringe anche chi li leggerebbe.
	tok := u["revisore"].do("POST", "/api/v1/me/tokens", map[string]any{"name": "sola lettura", "scopes": []string{"element.read"}}, http.StatusCreated)["token"].(string)
	if got := list(bearerDo(t, srv.URL, tok, "GET", "/api/v1/risks", nil, http.StatusOK)["items"]); len(got) != 0 {
		t.Errorf("un token con il solo element.read non legge il registro dei rischi, trovati %d", len(got))
	}
	tok = u["revisore"].do("POST", "/api/v1/me/tokens", map[string]any{"name": "rischi", "scopes": []string{"element.read", "risk.read"}}, http.StatusCreated)["token"].(string)
	if got := list(bearerDo(t, srv.URL, tok, "GET", "/api/v1/risks", nil, http.StatusOK)["items"]); len(got) != 3 {
		t.Errorf("un token con risk.read legge il registro dei rischi, trovati %d", len(got))
	}
}
