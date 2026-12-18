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
	"regia/internal/modules/knowledge"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Cose che si vedevano ma non si potevano gestire: proposta al comitato che si ritira, ambito del requisito che si
// cambia, pagina che passa a un altro spazio.

// Chi ha fatto la proposta la ritira finché è in attesa; gli altri no; dopo il ritiro si può riproporre.
func TestWithdrawnProposal(t *testing.T) {
	c := newComitatiEnv(t, "ritpro")
	c.seg.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": c.bodyID, "scheduled_at": "2037-03-01T10:00:00Z"}, http.StatusCreated)
	r := c.dm.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Archivio documentale", "sponsor_id": c.spo.member,
		"estimate_low_cents": 8_000_000, "estimate_high_cents": 10_000_000}, http.StatusCreated)
	view := "/api/v1/governance/requests/" + r["key"].(string) + "/proposals"
	c.dm.do("POST", view, map[string]any{"body_id": c.bodyID, "ask": "Approvare il budget."}, http.StatusCreated)
	p := c.obj(c.list(c.dm.do("GET", view, nil, http.StatusOK)["proposals"])[0])
	pid := p["id"].(string)
	if p["can_withdraw"] != true {
		t.Fatalf("chi ha proposto può ritirare: %v", p)
	}
	// Chi non l'ha fatta non la ritira, né la vede come ritirabile.
	c.mem.do("POST", "/api/v1/governance/proposals/"+pid+"/withdraw", nil, http.StatusForbidden)
	c.seg.do("POST", "/api/v1/governance/proposals/"+pid+"/withdraw", nil, http.StatusForbidden)
	c.dm.do("POST", "/api/v1/governance/proposals/non-esiste/withdraw", nil, http.StatusNotFound)

	got := c.dm.do("POST", "/api/v1/governance/proposals/"+pid+"/withdraw", nil, http.StatusOK)
	if w := c.obj(c.list(got["proposals"])[0]); w["status"] != "withdrawn" || w["can_withdraw"] == true {
		t.Fatalf("dopo il ritiro: %v", w)
	}
	c.dm.do("POST", "/api/v1/governance/proposals/"+pid+"/withdraw", nil, http.StatusUnprocessableEntity) // già trattata
	// Il segretario non la trova più tra le cose da fare, né può aggiungerla.
	for _, it := range c.list(c.seg.do("GET", "/api/v1/todo", nil, http.StatusOK)["meetings"]) {
		if c.obj(it)["kind"] == "meeting_proposal" {
			t.Fatalf("la voce resta dopo il ritiro: %v", it)
		}
	}
	c.seg.do("POST", "/api/v1/governance/proposals/"+pid+"/add", map[string]any{}, http.StatusUnprocessableEntity)
	if n := c.auditCount("governance.proposal.withdraw"); n != 1 {
		t.Fatalf("audit del ritiro: %d", n)
	}
	// Il segretario è avvisato.
	avvisato := false
	for _, n := range c.list(c.seg.do("GET", "/api/v1/notifications", nil, http.StatusOK)["items"]) {
		if c.obj(c.obj(n)["payload"])["event"] == "proposal_withdrawn" {
			avvisato = true
		}
	}
	if !avvisato {
		t.Fatal("il segretario non è avvisato del ritiro")
	}
	// Si può riproporre allo stesso organo.
	c.dm.do("POST", view, map[string]any{"body_id": c.bodyID, "ask": "Di nuovo, con il budget."}, http.StatusCreated)
	// Una proposta messa all'ordine del giorno non si ritira più.
	pid2 := ""
	for _, x := range c.list(c.dm.do("GET", view, nil, http.StatusOK)["proposals"]) {
		if c.obj(x)["status"] == "open" {
			pid2 = c.obj(x)["id"].(string)
		}
	}
	c.seg.do("POST", "/api/v1/governance/proposals/"+pid2+"/add", map[string]any{}, http.StatusOK)
	c.dm.do("POST", "/api/v1/governance/proposals/"+pid2+"/withdraw", nil, http.StatusUnprocessableEntity)
}

// L'ambito di un requisito di richiesta si cambia finché è proposto o accettato; una cella già lavorata non si perde.
func TestRequirementScope(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("ambreq-"+time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ambito", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision}); err != nil {
		t.Fatal(err)
	}
	add := func(name string, in tenant.MemberInput) {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	add("req", tenant.MemberInput{MemberType: "requester", Roles: []string{"requester"}})
	add("dm", tenant.MemberInput{Roles: []string{"editor"}, Groups: []string{"Demand management"}})
	add("sponsor", tenant.MemberInput{Roles: []string{"viewer"}})
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	rq := requirements.Register(eng, ap)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Reviews: rev, Requirements: rq,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, req, man, sponsor := u("admin"), u("req"), u("dm"), u("sponsor")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"FE;Frontend;alta;sì;personali;;\nREP;Reportistica;bassa;no;aggregati;;\n"}, http.StatusOK)
	apps := map[string]string{}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[obj(a)["code"].(string)] = obj(a)["id"].(string)
	}
	br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Area clienti", "sponsor_id": sponsor.member}, http.StatusCreated)
	brKey := br["key"].(string)
	impact := func(code string) string {
		return man.do("POST", "/api/v1/demand/requests/"+brKey+"/impacts", map[string]any{"application_id": apps[code], "estimate_effort_days": 5}, http.StatusCreated)["key"].(string)
	}
	feKey, repKey := impact("FE"), impact("REP")

	made := man.do("POST", "/api/v1/elements/"+brKey+"/requirements", map[string]any{"title": "Manuale aggiornato", "scope": "project", "verifier_team": "architecture"}, http.StatusCreated)
	r := obj(made["requirement"])
	key, id := r["key"].(string), r["id"].(string)
	if len(list(made["cells"])) != 2 {
		t.Fatalf("un requisito di progetto ha una cella per impatto: %v", made["cells"])
	}
	path := "/api/v1/requirements/" + key
	cells := func(v map[string]any) int { return len(list(v["cells"])) }

	// Solo chi può modificare il requisito; l'ambito e l'impatto devono essere ammessi.
	sponsor.do("PATCH", path, map[string]any{"scope": "application", "impact": feKey}, http.StatusForbidden)
	man.do("PATCH", path, map[string]any{"scope": "ovunque"}, http.StatusUnprocessableEntity)
	man.do("PATCH", path, map[string]any{"scope": "application"}, http.StatusUnprocessableEntity)
	man.do("PATCH", path, map[string]any{"scope": "application", "impact": "IMP-99999"}, http.StatusUnprocessableEntity)

	// Da tutta la richiesta a una sola applicazione: restano le celle di quell'impatto.
	v := man.do("PATCH", path, map[string]any{"scope": "application", "impact": feKey}, http.StatusOK)
	if i := obj(v["requirement"]); i["scope"] != "application" || i["impact_key"] != feKey || cells(v) != 1 {
		t.Fatalf("ristretto a FE: %v", v)
	}
	// Da un'applicazione all'altra.
	v = man.do("PATCH", path, map[string]any{"scope": "application", "impact": repKey}, http.StatusOK)
	if obj(v["requirement"])["impact_key"] != repKey || cells(v) != 1 || obj(list(v["cells"])[0])["impact_key"] != repKey {
		t.Fatalf("spostato su REP: %v", v)
	}
	// Di nuovo a tutta la richiesta: tornano le celle di ogni impatto.
	v = man.do("PATCH", path, map[string]any{"scope": "project"}, http.StatusOK)
	if i := obj(v["requirement"]); i["scope"] != "project" || i["impact_key"] != nil || cells(v) != 2 {
		t.Fatalf("di nuovo a tutta la richiesta: %v", v)
	}
	// La stessa scelta di prima non cambia niente.
	man.do("PATCH", path, map[string]any{"scope": "project"}, http.StatusOK)

	// Una cella realizzata non si perde: l'ambito non si restringe.
	admin.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Accettato"}, http.StatusOK)
	admin.do("POST", path+"/cells/"+feKey+"/ready", map[string]any{"note": "fatto"}, http.StatusOK)
	man.do("PATCH", path, map[string]any{"scope": "application", "impact": repKey}, http.StatusUnprocessableEntity)
	// Restringere proprio alla cella lavorata si può: non si toglie niente di lavorato.
	v = man.do("PATCH", path, map[string]any{"scope": "application", "impact": feKey}, http.StatusOK)
	if cells(v) != 1 || obj(list(v["cells"])[0])["status"] != "to_verify" {
		t.Fatalf("la cella lavorata resta com'è: %v", v["cells"])
	}
}

// Una pagina passa a un altro spazio con le sottopagine: la chiave cambia, la vecchia resta come alias.
func TestMovePageBetweenSpaces(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("kbsp-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, knowledge.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Documenti", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: prov}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ name, role string }{{"Autore", "editor"}, {"Lettore", "viewer"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: strings.ToLower(m.name) + "@" + slug + ".test", Name: m.name, Password: testPassword, Roles: []string{m.role}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	kb := knowledge.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Knowledge: kb,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	in := func(name string) *user {
		return login(t, srv.URL, strings.ToLower(name)+"@"+slug+".test", testPassword)
	}
	admin, autore, lettore := in("admin"), in("Autore"), in("Lettore")

	autore.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	autore.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "ARCH", "name": "Architettura"}, http.StatusCreated)
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "PRV", "name": "Riservato", "access": "restricted"}, http.StatusCreated)
	mk := func(space, title, parent string) string {
		body := map[string]any{"title": title, "body": "Testo di " + title}
		if parent != "" {
			body["parent"] = parent
		}
		return autore.do("POST", "/api/v1/kb/spaces/"+space+"/pages", body, http.StatusCreated)["page"].(map[string]any)["key"].(string)
	}
	madre := mk("DOC", "Guida madre", "")
	figlia := mk("DOC", "Guida figlia", madre)
	radice := mk("ARCH", "Radice di arrivo", "")

	// Permessi: chi non scrive nello spazio di partenza, chi non vede quello di arrivo, chi non vi scrive.
	lettore.do("POST", "/api/v1/kb/pages/"+madre+"/move", map[string]any{"space": "ARCH"}, http.StatusForbidden)
	autore.do("POST", "/api/v1/kb/pages/"+madre+"/move", map[string]any{"space": "PRV"}, http.StatusUnprocessableEntity)
	autore.do("POST", "/api/v1/kb/pages/"+madre+"/move", map[string]any{"space": "NESSUNO"}, http.StatusUnprocessableEntity)
	// Il genitore deve stare nello spazio di arrivo.
	autore.do("POST", "/api/v1/kb/pages/"+madre+"/move", map[string]any{"space": "ARCH", "parent": figlia}, http.StatusUnprocessableEntity)

	v := autore.do("POST", "/api/v1/kb/pages/"+madre+"/move", map[string]any{"space": "ARCH", "parent": radice}, http.StatusOK)
	p := v["page"].(map[string]any)
	nuova := p["key"].(string)
	if p["space_key"] != "ARCH" || !strings.HasPrefix(nuova, "ARCH-") || nuova == madre {
		t.Fatalf("pagina spostata: %v", p)
	}
	// La vecchia chiave continua a portare alla pagina; anche la figlia è passata.
	if old := autore.do("GET", "/api/v1/kb/pages/"+madre, nil, http.StatusOK)["page"].(map[string]any); old["key"] != nuova {
		t.Fatalf("alias della vecchia chiave: %v", old)
	}
	fg := autore.do("GET", "/api/v1/kb/pages/"+figlia, nil, http.StatusOK)["page"].(map[string]any)
	if fg["space_key"] != "ARCH" || !strings.HasPrefix(fg["key"].(string), "ARCH-") || fg["parent_id"] != p["id"] {
		t.Fatalf("sottopagina: %v", fg)
	}
	if pages := autore.do("GET", "/api/v1/kb/spaces/DOC", nil, http.StatusOK)["pages"].([]any); len(pages) != 0 {
		t.Fatalf("lo spazio di partenza dovrebbe restare vuoto: %v", pages)
	}
	if pages := autore.do("GET", "/api/v1/kb/spaces/ARCH", nil, http.StatusOK)["pages"].([]any); len(pages) != 3 {
		t.Fatalf("lo spazio di arrivo dovrebbe avere tre pagine: %v", pages)
	}
	// Una nuova pagina nello spazio di arrivo non riprende i numeri già dati.
	if nk := mk("ARCH", "Altra", ""); nk == nuova || nk == fg["key"] {
		t.Fatalf("chiave ripetuta: %s", nk)
	}
}
