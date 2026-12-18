//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/ai"
	"regia/internal/api"
	"regia/internal/devtools/fakeai"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Analisi all'invio della richiesta: spenta (AI spenta o interruttore spento) non succede niente;
// accesa, dopo l'invio dal portale Regia propone in background la categoria di rischio fra i
// valori del campo «categoria_rischio» e le applicazioni impattate. Il richiedente del portale
// non vede né l'esito né le proposte; chi fa l'analisi accetta o scarta la categoria (il valore
// entra nel campo) e decide gli impatti come gli altri. Una categoria fuori elenco si scarta, un
// campo già valorizzato non si propone, un errore del fornitore resta nell'esito e non ferma la
// creazione; ogni chiamata e ogni decisione è nel registro.
func TestAIAnalisiInvio(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("aiv-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Analisi all'invio", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req":     {MemberType: "requester", Roles: []string{"requester"}},
		"dm":      {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"arch":    {Roles: []string{"architect"}},
		"curioso": {Roles: []string{"viewer"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Report: report.Register(eng),
		Log:    slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web:    os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, req, man, arch, curioso := u("admin"), u("req"), u("dm"), u("arch"), u("curioso")
	count := func(q string, args ...any) (n int) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error { return tx.QueryRow(ctx, q, args...).Scan(&n) }); err != nil {
			t.Fatal(err)
		}
		return n
	}
	// submit invia una richiesta dal portale e ne restituisce chiave e id.
	submit := func(title, desc string) (string, string) {
		t.Helper()
		dr := req.do("POST", "/api/v1/portal/drafts", map[string]any{"type": "business_request", "title": title, "data": map[string]any{"description": desc}}, http.StatusCreated)
		el := req.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
		return el["key"].(string), el["id"].(string)
	}
	intake := func(key string) map[string]any {
		t.Helper()
		return cObj(man.do("GET", "/api/v1/demand/requests/"+key+"/ai-intake", nil, http.StatusOK)["analysis"])
	}
	// done aspetta la fine dell'analisi in background.
	done := func(key string) map[string]any {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for {
			a := intake(key)
			if a != nil && a["state"] == "done" {
				return a
			}
			if time.Now().After(deadline) {
				t.Fatalf("analisi all'invio di %s non finita: %v", key, a)
			}
			time.Sleep(50 * time.Millisecond)
		}
	}

	// --- Catalogo e campo della categoria di rischio configurato dall'organizzazione.
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"FE;Frontend area clienti;alta;no;personali;Web;Area clienti\n" +
		"PAY;Modulo pagamenti;alta;sì;finanziari;Payments;Pagamenti\n" +
		"REP;Reportistica direzionale;bassa;no;aggregati;Dati;\n"
	arch.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range cList(arch.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[cObj(a)["code"].(string)] = cObj(a)["id"].(string)
	}
	field := admin.do("POST", "/api/v1/fields", map[string]any{"key": ai.RiskCategoryField, "name": "Categoria di rischio", "data_type": "enum",
		"options": []map[string]any{{"name": "Sicurezza informatica"}, {"name": "Continuità operativa"}, {"name": "Conformità normativa"}}}, http.StatusCreated)
	opt := map[string]string{}
	for _, o := range cList(field["options"]) {
		opt[cObj(o)["name"].(string)] = cObj(o)["id"].(string)
	}
	admin.do("PUT", "/api/v1/fields/"+ai.RiskCategoryField+"/types/business_request", map[string]any{}, http.StatusOK)

	text := "Vogliamo alzare la sicurezza informatica del modulo pagamenti contro le frodi."
	// --- AI spenta: l'invio funziona e non c'è nessuna analisi.
	k0, _ := submit("Pagamenti più sicuri", text)
	if a := intake(k0); a != nil {
		t.Fatalf("analisi con l'AI spenta: %v", a)
	}

	// --- AI accesa ma analisi all'invio spenta: ancora niente, nessuna chiamata.
	fake := admin.do("POST", "/api/v1/ai/providers", map[string]any{"kind": "fake", "name": "Finto"}, http.StatusCreated)
	settings := map[string]any{"enabled": true, "fast": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelFast},
		"deep": map[string]any{"provider_id": fake["id"], "model": fakeai.ModelDeep}}
	admin.do("PUT", "/api/v1/ai/settings", settings, http.StatusOK)
	if st := man.do("GET", "/api/v1/ai/status", nil, http.StatusOK); st["submit_analysis"] != false {
		t.Fatalf("stato con l'analisi spenta: %v", st)
	}
	k1, _ := submit("Pagamenti più sicuri, di nuovo", text)
	if a := intake(k1); a != nil || count(`select count(*) from ai_calls`) != 0 {
		t.Fatalf("analisi con l'interruttore spento: %v", a)
	}

	// --- Accesa: categoria e impatti proposti dopo l'invio.
	settings["submit_analysis"] = true
	if v := admin.do("PUT", "/api/v1/ai/settings", settings, http.StatusOK); cObj(v["settings"])["submit_analysis"] != true {
		t.Fatalf("impostazioni: %v", v["settings"])
	}
	if st := man.do("GET", "/api/v1/ai/status", nil, http.StatusOK); st["submit_analysis"] != true {
		t.Fatalf("stato con l'analisi accesa: %v", st)
	}
	key, rid := submit("Pagamenti più sicuri contro le frodi", text)
	a := done(key)
	risk := cObj(a["risk"])
	if a["risk_outcome"] != ai.IntakeOK || a["impacts_outcome"] != ai.IntakeOK || a["impacts"] != float64(1) || a["open"] != float64(1) ||
		risk["value"] != "Sicurezza informatica" || risk["option_id"] != opt["Sicurezza informatica"] || risk["status"] != "proposed" ||
		risk["field"] != ai.RiskCategoryField || risk["current"] != nil || !strings.Contains(risk["reason"].(string), "sicurezza informatica") {
		t.Fatalf("esito dell'analisi: %v", fmtJSON(a))
	}
	// Il contenuto va al modello come dato, con le sole categorie dell'elenco.
	var riskReq *ai.Request
	for _, r := range fakeai.Requests(fakeai.ModelFast) {
		if strings.Contains(r.System, ai.RiskSystemMarker) {
			riskReq = &r
		}
	}
	if riskReq == nil || strings.Contains(riskReq.System, "frodi") || !strings.Contains(riskReq.Messages[0].Text, `<dati origine="categorie">`) ||
		!strings.Contains(riskReq.Messages[0].Text, "- Continuità operativa") {
		t.Fatalf("richiesta della categoria al modello: %v", riskReq)
	}
	// Registro: le due chiamate, a nome di chi ha inviato.
	if n := count(`select count(*) from ai_calls c join members m on m.tenant_id = c.tenant_id and m.id = c.member_id
		where c.outcome = 'ok' and m.display_name = 'req' and $1 = any(c.element_ids) and c.feature in ('classificazione', 'impatti')`, rid); n != 2 {
		t.Fatalf("registro delle chiamate: %d", n)
	}

	// --- Il richiedente (e chi legge soltanto) non vede né l'esito né le proposte.
	req.do("GET", "/api/v1/demand/requests/"+key+"/ai-intake", nil, http.StatusForbidden)
	req.do("GET", "/api/v1/demand/requests/"+key+"/ai-impacts", nil, http.StatusForbidden)
	req.do("POST", "/api/v1/demand/requests/"+key+"/ai-intake/risk", map[string]any{"accept": true}, http.StatusForbidden)
	curioso.do("GET", "/api/v1/demand/requests/"+key+"/ai-intake", nil, http.StatusForbidden)
	if pr := req.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK); strings.Contains(fmtJSON(pr), "Sicurezza informatica") ||
		strings.Contains(fmtJSON(pr), "Modulo pagamenti") {
		t.Fatalf("il portale mostra le proposte: %v", fmtJSON(pr))
	}

	// --- Le proposte di impatto dell'invio le vede chiunque faccia l'analisi.
	base := "/api/v1/demand/requests/" + key + "/ai-impacts"
	for _, who := range []*user{man, admin} {
		props := cList(who.do("GET", base, nil, http.StatusOK)["proposals"])
		if len(props) != 1 || cObj(props[0])["application_id"] != apps["PAY"] || cObj(props[0])["at_submit"] != true || cObj(props[0])["origin"] != "regia" {
			t.Fatalf("proposte dell'invio: %v", fmtJSON(props))
		}
	}

	// --- Decisione della categoria: il valore entra nel campo, con i permessi di chi accetta.
	dec := cObj(man.do("POST", "/api/v1/demand/requests/"+key+"/ai-intake/risk", map[string]any{"accept": true}, http.StatusOK)["analysis"])
	if r := cObj(dec["risk"]); r["status"] != "accepted" || r["current"] != "Sicurezza informatica" {
		t.Fatalf("categoria accettata: %v", fmtJSON(dec))
	}
	el := cObj(man.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"])
	if cObj(el["fields"])[ai.RiskCategoryField] != opt["Sicurezza informatica"] {
		t.Fatalf("campo dopo l'accettazione: %v", el["fields"])
	}
	man.do("POST", "/api/v1/demand/requests/"+key+"/ai-intake/risk", map[string]any{"accept": false}, http.StatusConflict)
	if n := count(`select count(*) from ai_calls where feature = 'classificazione' and model = 'proposta:categoria_rischio' and outcome = 'accepted_by_user' and $1 = any(element_ids)`, rid); n != 1 {
		t.Fatalf("decisione nel registro: %d", n)
	}
	// Gli impatti si creano come le altre proposte.
	pid := cObj(cList(man.do("GET", base, nil, http.StatusOK)["proposals"])[0])["id"]
	if r := man.do("POST", base+"/decide", map[string]any{"accept": []any{map[string]any{"id": pid}}}, http.StatusOK); len(cList(r["created"])) != 1 {
		t.Fatalf("impatto dalla proposta dell'invio: %v", fmtJSON(r))
	}
	if a := intake(key); a["open"] != float64(0) {
		t.Fatalf("proposte aperte dopo la decisione: %v", a)
	}

	// --- Creazione interna: una categoria fuori elenco si scarta; scartata, il campo resta vuoto.
	inv := man.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta di prova", "description": "Ti chiedo di inventa una categoria."}, http.StatusCreated)
	if a := done(inv["key"].(string)); a["risk_outcome"] != ai.IntakeOK || a["risk"] != nil {
		t.Fatalf("categoria fuori elenco: %v", fmtJSON(a))
	}
	k2, _ := submit("Piano di continuità del frontend", "Serve un piano di continuità operativa per il frontend area clienti.")
	if a := done(k2); cObj(a["risk"])["value"] != "Continuità operativa" {
		t.Fatalf("seconda categoria: %v", fmtJSON(a))
	}
	man.do("POST", "/api/v1/demand/requests/"+k2+"/ai-intake/risk", map[string]any{"accept": false}, http.StatusOK)
	if el := cObj(man.do("GET", "/api/v1/elements/"+k2, nil, http.StatusOK)["element"]); cObj(el["fields"])[ai.RiskCategoryField] != nil {
		t.Fatalf("campo dopo lo scarto: %v", el["fields"])
	}

	// --- Il campo già valorizzato non si propone.
	set := man.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Già classificata", "description": text,
		"fields": map[string]any{ai.RiskCategoryField: opt["Conformità normativa"]}}, http.StatusCreated)
	if a := done(set["key"].(string)); a["risk_outcome"] != ai.IntakeAlreadySet || a["risk"] != nil {
		t.Fatalf("campo già valorizzato: %v", fmtJSON(a))
	}

	// --- Un errore del fornitore resta nell'esito e non ferma l'invio.
	fakeai.Program("invio-errore", fakeai.Step{Err: &ai.ProviderError{Code: "overloaded", Msg: "occupato"}})
	settings["fast"] = map[string]any{"provider_id": fake["id"], "model": "scenario:invio-errore"}
	admin.do("PUT", "/api/v1/ai/settings", settings, http.StatusOK)
	k3, _ := submit("Pagamenti sicuri anche di notte", text)
	if a := done(k3); a["risk_outcome"] != "overloaded" || a["impacts_outcome"] != ai.IntakeOK || a["risk"] != nil {
		t.Fatalf("errore del fornitore: %v", fmtJSON(a))
	}

	// --- Senza il campo configurato: nessuna categoria, gli impatti sì.
	admin.do("PATCH", "/api/v1/fields/"+ai.RiskCategoryField, map[string]any{"archived": true}, http.StatusOK)
	k4, _ := submit("Pagamenti senza categoria", text)
	if a := done(k4); a["risk_outcome"] != ai.IntakeNoField || a["impacts_outcome"] != ai.IntakeOK {
		t.Fatalf("campo non configurato: %v", fmtJSON(a))
	}
}
