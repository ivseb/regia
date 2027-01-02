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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// bulkReqEnv è un progetto con due parti, CRM (team Web) e Sito, nato da una richiesta: lo coordina pm. Verifica la
// Sicurezza: ver, e lead, che però è anche il responsabile del team Web.
type bulkReqEnv struct {
	t                               *testing.T
	admin, pm, ver, lead, out, boss *user
	project, projectID, request     string
}

func newBulkReqEnv(t *testing.T) *bulkReqEnv {
	t.Helper()
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("rbv-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Requisiti in blocco", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()})
	if err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"pm":   {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"ver":  {Roles: []string{"assessor"}, Units: []string{"security"}},
		"lead": {Roles: []string{"assessor"}, Units: []string{"security"}},
		"out":  {Roles: []string{"assessor"}},
		"boss": {Roles: []string{"tenant_admin"}},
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
		Reviews: reviews.Register(eng), Requirements: requirements.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	t.Cleanup(srv.Close)
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	e := &bulkReqEnv{t: t, admin: u("admin"), pm: u("pm"), ver: u("ver"), lead: u("lead"), out: u("out"), boss: u("boss")}

	web := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": e.lead.member}, http.StatusCreated)["id"]
	e.admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{
		"csv": "codice;nome;criticita\nCRM;CRM clienti;bassa\nSITO;Sito pubblico;bassa\n"}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range asList(e.admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[asObj(a)["code"].(string)] = asObj(a)["id"].(string)
	}
	p := e.admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo CRM", "template": "mixed"}, http.StatusCreated)
	e.project, e.projectID = p["key"].(string), p["id"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+p["id"].(string)+"/stakeholders/project_manager", map[string]any{"member_id": e.pm.member, "reason": "coordina"}, http.StatusOK)
	for app, team := range map[string]any{"CRM": web, "SITO": nil} {
		e.admin.do("POST", "/api/v1/projects/"+e.project+"/items", map[string]any{"kind": "work_package", "title": app,
			"delivery_mode": "agile", "application_id": apps[app], "team_id": team}, http.StatusCreated)
	}
	r := e.pm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo CRM"}, http.StatusCreated)
	e.request = r["key"].(string)
	if _, err := d.Owner.Exec(ctx, `insert into project_requests (tenant_id, project_id, request_id)
		select tenant_id, $2, id from elements where tenant_id = $1 and ref = $3`, ten.TenantID, p["id"], e.request); err != nil {
		t.Fatal(err)
	}
	return e
}

// require crea un requisito sul progetto o sulla richiesta, con il suo metodo di verifica; lo verifica la Sicurezza.
func (e *bulkReqEnv) require(on, title, method string) string {
	e.t.Helper()
	in := map[string]any{"title": title, "text": title, "scope": "project", "verification_method": method, "verifier_team": "security"}
	if method == "evidence" {
		in["verification_check"] = "secrets"
	}
	return asObj(e.pm.do("POST", "/api/v1/elements/"+on+"/requirements", in, http.StatusCreated)["requirement"])["key"].(string)
}

func (e *bulkReqEnv) bulk(u *user, in map[string]any, status int) map[string]any {
	e.t.Helper()
	return u.do("POST", "/api/v1/elements/"+e.project+"/requirements/bulk", in, status)
}

// counts sono i numeri dei pulsanti: quanti requisiti si possono accettare, realizzare e verificare in blocco.
func (e *bulkReqEnv) counts(u *user, query string) [3]int64 {
	e.t.Helper()
	c := u.do("GET", "/api/v1/elements/"+e.project+"/requirements/bulk"+query, nil, http.StatusOK)
	return [3]int64{i64(c["accept"]), i64(c["ready"]), i64(c["verify"])}
}

// reasons conta le righe lasciate fuori per motivo.
func reasons(res map[string]any) map[string]int {
	out := map[string]int{}
	for _, x := range asList(res["skipped"]) {
		if asObj(x)["detail"] == "" {
			out["senza spiegazione"]++
		}
		out[asObj(x)["reason"].(string)]++
	}
	return out
}

func sameReasons(got, want map[string]int) bool { return fmtJSON(got) == fmtJSON(want) }

// Chi verifica conferma in una volta tutte le celle pronte. Restano fuori, con il motivo, quelle che chiedono una prova
// precisa e quelle che ha realizzato il suo team; ogni cella ha la sua verifica firmata, con la nota e il collegamento.
func TestRequirementsBulkVerify(t *testing.T) {
	e := newBulkReqEnv(t)
	plan, log := e.require(e.project, "Piano di test", "manual"), e.require(e.project, "Registro degli accessi", "manual")
	e.require(e.project, "Nessuna falla grave", "pentest")
	e.require(e.project, "Nessun segreto nel codice", "evidence")
	if c := e.counts(e.ver, ""); c != [3]int64{0, 0, 0} {
		t.Fatalf("niente da verificare, nessun pulsante: %v", c)
	}
	e.bulk(e.pm, map[string]any{"action": "accept"}, http.StatusOK)
	e.bulk(e.pm, map[string]any{"action": "ready"}, http.StatusOK)
	for who, want := range map[*user]int{e.ver: 1, e.out: 0, e.pm: 0} {
		var told int
		if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from notifications where member_id::text = $1 and payload->>'event' = 'bulk_ready'`,
			who.member).Scan(&told); err != nil || told != want {
			t.Fatalf("un avviso solo, e solo a chi verifica: %d, attesi %d (%v)", told, want, err)
		}
	}
	if c := e.counts(e.ver, ""); c != [3]int64{0, 0, 4} {
		t.Fatalf("due requisiti su due parti: %v", c)
	}
	if c := e.counts(e.lead, ""); c[2] != 2 {
		t.Fatalf("chi è del team Web verifica solo il Sito: %v", c)
	}
	if c := e.counts(e.out, ""); c[2] != 0 {
		t.Fatalf("chi non verifica niente non ha il pulsante: %v", c)
	}

	// L'anteprima non scrive niente e non vuole ancora la nota.
	pv := e.bulk(e.lead, map[string]any{"action": "verify", "dry_run": true}, http.StatusOK)
	if len(asList(pv["done"])) != 2 || !sameReasons(reasons(pv), map[string]int{"needs_check": 2, "needs_test": 2, "sod": 2}) {
		t.Fatalf("anteprima di chi realizza il CRM: %v", pv)
	}
	if c := e.counts(e.ver, ""); c[2] != 4 {
		t.Fatalf("l'anteprima non deve scrivere: %v", c)
	}
	if no := e.bulk(e.out, map[string]any{"action": "verify", "dry_run": true}, http.StatusOK); len(asList(no["done"])) != 0 || reasons(no)["not_verifier"] != 4 {
		t.Fatalf("chi non è verificatore: %v", no)
	}
	if r := e.bulk(e.ver, map[string]any{"action": "verify"}, http.StatusUnprocessableEntity); r["field"] != "note" {
		t.Fatalf("senza nota non c'è evidenza: %v", r)
	}
	e.bulk(e.ver, map[string]any{"action": "verify", "note": "Visto", "link": "ftp://prove"}, http.StatusUnprocessableEntity)

	done := e.bulk(e.ver, map[string]any{"action": "verify", "note": "Controllati in collaudo", "link": "https://prove.example.test/1", "exclude": []string{log}}, http.StatusOK)
	if len(asList(done["done"])) != 2 || reasons(done)["excluded"] != 2 {
		t.Fatalf("verifica in blocco: %v", done)
	}
	v := e.ver.do("GET", "/api/v1/requirements/"+plan, nil, http.StatusOK)
	signed := map[any]bool{}
	for _, x := range asList(v["verifications"]) {
		r := asObj(x)
		if r["outcome"] != "verified" || r["by"] != "ver" || r["note"] != "Controllati in collaudo" || r["method"] != "manual" ||
			!strings.Contains(fmtJSON(r["links"]), "https://prove.example.test/1") {
			t.Fatalf("verifica firmata come quella singola: %v", r)
		}
		signed[r["signature"]] = true
	}
	if len(signed) != 2 || asObj(v["requirement"])["stage"] != "verified" {
		t.Fatalf("una firma per cella e il requisito verificato: %v, %v", signed, asObj(v["requirement"])["stage"])
	}
	if c := e.counts(e.ver, ""); c[2] != 2 {
		t.Fatalf("restano quelle escluse: %v", c)
	}
	var told int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from notifications where member_id::text = $1 and payload->>'event' = 'bulk_verified'`,
		e.pm.member).Scan(&told); err != nil || told != 1 {
		t.Fatalf("un avviso solo a chi li realizza: %d (%v)", told, err)
	}
	// Chi amministra senza essere verificatore lo fa d'ufficio: la nota è la motivazione.
	if r := e.bulk(e.boss, map[string]any{"action": "verify", "note": "Chi verifica è assente"}, http.StatusOK); r["by_admin"] != true || len(asList(r["done"])) != 2 {
		t.Fatalf("verifica d'ufficio: %v", r)
	}
	var bulk, exOfficio int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) filter (where action = 'requirement.bulk_verify'),
		count(*) filter (where action = 'admin.by_admin' and payload->>'reason' = 'Chi verifica è assente') from audit_log where entity_id::text = $1`,
		e.projectID).Scan(&bulk, &exOfficio); err != nil || bulk != 2 || exOfficio != 1 {
		t.Fatalf("registro: due verifiche in blocco, una sola traccia d'ufficio: %d, %d (%v)", bulk, exOfficio, err)
	}
}

// Chi coordina accetta in una volta tutti i requisiti del progetto, anche quelli rimasti sulla richiesta da cui è nato;
// il conteggio che mostra il pulsante va a zero. Chi non li può accettare non ha niente da fare.
func TestRequirementsBulkAcceptWholeProject(t *testing.T) {
	e := newBulkReqEnv(t)
	e.require(e.project, "Piano di test", "manual")
	e.require(e.request, "Registro dei rischi", "manual")
	if c := e.counts(e.pm, ""); c[0] != 1 {
		t.Fatalf("senza le richieste conta solo il progetto: %v", c)
	}
	const all = "?with_requests=true"
	if c := e.counts(e.pm, all); c[0] != 2 {
		t.Fatalf("progetto e richiesta insieme: %v", c)
	}
	if c := e.counts(e.ver, all); c != [3]int64{0, 0, 0} {
		t.Fatalf("chi non coordina non accetta: %v", c)
	}
	in := map[string]any{"action": "accept", "filter": map[string]any{"with_requests": true}}
	if r := e.bulk(e.pm, in, http.StatusOK); len(asList(r["done"])) != 2 || len(asList(r["skipped"])) != 0 {
		t.Fatalf("accettati insieme: %v", r)
	}
	if c := e.counts(e.pm, all); c[0] != 0 {
		t.Fatalf("non resta niente da accettare: %v", c)
	}
}
