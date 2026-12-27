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

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/demand"
	"regia/internal/modules/report"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Portale. La voce del catalogo dice chi è lo sponsor: il richiedente lo
// sceglie nel modulo, oppure vale il responsabile dell'unità richiedente; senza, la richiesta dice chi lo
// indicherà. Rimandata al richiedente con un commento, la richiesta mostra «Perché è tornata da te» e si
// modifica con il modulo già compilato; la respinta mostra la motivazione.
func TestPortalSponsorReturn(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("prt-"+time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Ritorno", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision}})
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for name, in := range map[string]tenant.MemberInput{
		"req":     {MemberType: "requester", Roles: []string{"requester"}, Name: "Rita Richiedente"},
		"altro":   {MemberType: "requester", Roles: []string{"requester"}, Name: "Aldo Altro"},
		"dm":      {Roles: []string{"editor"}, Groups: []string{"Demand management"}, Name: "Dario Demand"},
		"boss":    {Roles: []string{"viewer"}, Name: "Bruno Capo"},
		"manager": {Roles: []string{"viewer"}, Name: "Marta Unità"},
	} {
		in.TenantSlug, in.Email, in.Password = slug, name+"@"+slug+".test", testPassword
		id, err := tenant.AddMember(ctx, d, in)
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	run := func(fn func(tx pgx.Tx) error) {
		t.Helper()
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn); err != nil {
			t.Fatal(err)
		}
	}
	var unit string
	run(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `insert into org_units (tenant_id, name, manager_id) values (app_tenant(), 'Vendite', $1) returning id::text`, ids["manager"]).Scan(&unit)
	})
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	rep := report.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Report: rep,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	req := login(t, srv.URL, "req@"+slug+".test", testPassword)
	altro := login(t, srv.URL, "altro@"+slug+".test", testPassword)
	man := login(t, srv.URL, "dm@"+slug+".test", testPassword)

	// --- La voce dice chi è lo sponsor --------------------------------------------------
	const entry = "business_request"
	setSponsor := func(rule map[string]any, want int) {
		t.Helper()
		cfg := admin.do("GET", "/api/v1/portal/catalog", nil, http.StatusOK)
		var form map[string]any
		for _, e := range list(cfg["entries"]) {
			if obj(e)["key"] == entry {
				form = obj(obj(e)["form"])
			}
		}
		if form == nil {
			t.Fatalf("voce %s: %v", entry, cfg["entries"])
		}
		form["sponsor"] = rule
		admin.do("PUT", "/api/v1/portal/catalog/"+entry, map[string]any{"form": form}, want)
		if want == http.StatusOK {
			admin.do("POST", "/api/v1/portal/catalog/"+entry+"/publish", nil, http.StatusOK)
		}
	}
	// Senza scelta, il richiedente legge che lo indicherà il demand manager.
	view := func(u *user) map[string]any {
		t.Helper()
		for _, e := range list(u.do("GET", "/api/v1/portal", nil, http.StatusOK)["entries"]) {
			if obj(e)["key"] == entry {
				return obj(e)
			}
		}
		t.Fatalf("voce %s non visibile", entry)
		return nil
	}
	if v := view(req); v["sponsor"] != nil || !strings.Contains(v["sponsor_text"].(string), "demand manager") {
		t.Fatalf("voce senza scelta dello sponsor: %v %v", v["sponsor"], v["sponsor_text"])
	}
	setSponsor(map[string]any{"mode": "member"}, http.StatusUnprocessableEntity)
	setSponsor(map[string]any{"mode": "member", "member_id": ids["req"]}, http.StatusUnprocessableEntity) // solo portale: non fa lo sponsor
	setSponsor(map[string]any{"mode": "chissà"}, http.StatusUnprocessableEntity)
	setSponsor(map[string]any{"mode": "requester"}, http.StatusOK)
	if v := view(req); v["sponsor"] != "requester" {
		t.Fatalf("voce con lo sponsor scelto dal richiedente: %v", v["sponsor"])
	}
	// Le persone si cercano per nome; chi è solo del portale non compare.
	found := list(req.do("GET", "/api/v1/portal/people?q=brU", nil, http.StatusOK)["items"])
	if len(found) != 1 || obj(found[0])["name"] != "Bruno Capo" || obj(found[0])["key"] != ids["boss"] {
		t.Fatalf("ricerca dello sponsor: %v", found)
	}
	if got := list(req.do("GET", "/api/v1/portal/people?q=Aldo", nil, http.StatusOK)["items"]); len(got) != 0 {
		t.Fatalf("i richiedenti non fanno da sponsor: %v", got)
	}
	if got := list(req.do("GET", "/api/v1/portal/people?q=%25", nil, http.StatusOK)["items"]); len(got) != 0 {
		t.Fatalf("il carattere jolly non elenca tutti: %v", got)
	}

	submit := func(u *user, title string, data map[string]any) (string, string) {
		t.Helper()
		dr := u.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": entry, "title": title, "data": data}, http.StatusCreated)
		el := u.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusCreated)
		return el["id"].(string), el["key"].(string)
	}
	portalReq := func(u *user, key string) map[string]any {
		t.Helper()
		return u.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)
	}
	sponsorOf := func(key string) []string {
		var out []string
		for _, p := range list(portalReq(req, key)["followed_by"]) {
			if obj(p)["role"] == "Sponsor" {
				out = append(out, obj(p)["name"].(string))
			}
		}
		return out
	}
	id, key := submit(req, "Cruscotto vendite", map[string]any{"description": "Serve un cruscotto.", "sponsor_id": ids["boss"], "requesting_unit_id": unit})
	if sp := sponsorOf(key); len(sp) != 1 || sp[0] != "Bruno Capo" {
		t.Fatalf("sponsor scelto dal richiedente: %v", sp)
	}
	if note := portalReq(req, key)["sponsor_note"]; note != nil {
		t.Fatalf("con lo sponsor non serve la nota: %v", note)
	}
	// Senza sponsor scelto: la richiesta dice chi lo indicherà.
	_, key2 := submit(req, "Badge visitatori", map[string]any{"description": "Badge."})
	if note, _ := portalReq(req, key2)["sponsor_note"].(string); !strings.Contains(note, "«Demand management»") {
		t.Fatalf("nota sullo sponsor mancante: %q", note)
	}
	// Uno sponsor che non esiste blocca l'invio, e la bozza resta.
	dr := req.do("POST", "/api/v1/portal/drafts", map[string]any{"entry": entry, "title": "Sponsor sbagliato", "data": map[string]any{"sponsor_id": ids["altro"]}}, http.StatusCreated)
	req.do("POST", "/api/v1/portal/drafts/"+dr["id"].(string)+"/submit", nil, http.StatusUnprocessableEntity)
	req.do("DELETE", "/api/v1/portal/drafts/"+dr["id"].(string), nil, http.StatusNoContent)

	// Responsabile dell'unità richiedente.
	setSponsor(map[string]any{"mode": "unit_manager"}, http.StatusOK)
	_, key3 := submit(req, "Listino nuovo", map[string]any{"description": "Listino.", "requesting_unit_id": unit})
	if sp := sponsorOf(key3); len(sp) != 1 || sp[0] != "Marta Unità" {
		t.Fatalf("sponsor dal responsabile dell'unità: %v", sp)
	}
	// La richiesta l'apre proprio il responsabile: lo sponsor è quello dell'unità sopra, mai lui.
	var sub string
	run(func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `insert into org_units (tenant_id, name, manager_id, parent_id) values (app_tenant(), 'Vendite nord', $1, $2) returning id::text`, ids["dm"], unit).Scan(&sub)
	})
	sponsorIn := func(key string) []string {
		var out []string
		for _, p := range list(man.do("GET", "/api/v1/portal/requests/"+key, nil, http.StatusOK)["followed_by"]) {
			if obj(p)["role"] == "Sponsor" {
				out = append(out, obj(p)["name"].(string))
			}
		}
		return out
	}
	_, own := submit(man, "Furgoni nuovi", map[string]any{"description": "Furgoni.", "requesting_unit_id": sub})
	if sp := sponsorIn(own); len(sp) != 1 || sp[0] != "Marta Unità" {
		t.Fatalf("sponsor di chi risponde dell'unità e apre la richiesta: %v", sp)
	}
	// Persona fissa: se la richiesta è sua lo sponsor resta da indicare.
	setSponsor(map[string]any{"mode": "member", "member_id": ids["dm"]}, http.StatusOK)
	_, own = submit(man, "Pneumatici", map[string]any{"description": "Pneumatici.", "requesting_unit_id": sub})
	if sp := sponsorIn(own); len(sp) != 0 {
		t.Fatalf("chi apre la richiesta non ne è lo sponsor: %v", sp)
	}
	// Nella ricerca dello sponsor chi scrive non trova sé stesso.
	if got := list(man.do("GET", "/api/v1/portal/people?q=Dario", nil, http.StatusOK)["items"]); len(got) != 0 {
		t.Fatalf("chi apre la richiesta non si propone come sponsor: %v", got)
	}
	setSponsor(map[string]any{"mode": "requester"}, http.StatusOK)

	// --- Rimandata al richiedente con il commento ----------------------------------------
	pr := portalReq(req, key)
	if pr["returned"] != nil || pr["edit"] != nil {
		t.Fatalf("appena inviata non c'è ritorno né modifica: %v %v", pr["returned"], pr["edit"])
	}
	man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Bozza", "comment": "Manca il volume annuo degli ordini."}, http.StatusOK)
	pr = portalReq(req, key)
	ret := obj(pr["returned"])
	if ret["kind"] != "back" || ret["comment"] != "Manca il volume annuo degli ordini." || ret["by"] != "Dario Demand" || ret["to"] != "Bozza" {
		t.Fatalf("«Perché è tornata da te»: %v", pr["returned"])
	}
	edit := obj(pr["edit"])
	data := obj(edit["data"])
	if edit["entry"] != entry || edit["title"] != "Cruscotto vendite" || data["description"] != "Serve un cruscotto." || data["sponsor_id"] != ids["boss"] || edit["sponsor_name"] != "Bruno Capo" {
		t.Fatalf("modulo già compilato: %v", edit)
	}
	if !strings.Contains(pr["text"].(string), "modificarla") {
		t.Fatalf("testo della bozza: %v", pr["text"])
	}
	// Chi non è il richiedente non la modifica; la versione vecchia non sovrascrive.
	body := map[string]any{"title": "Cruscotto vendite e volumi", "version": edit["version"],
		"data": map[string]any{"description": "Serve un cruscotto. Volume annuo: 12.000 ordini.", "sponsor_id": ids["manager"], "requesting_unit_id": unit}}
	altro.do("PUT", "/api/v1/portal/requests/"+key, body, http.StatusNotFound)
	stale := map[string]any{"title": body["title"], "data": body["data"], "version": edit["version"].(float64) - 1}
	req.do("PUT", "/api/v1/portal/requests/"+key, stale, http.StatusConflict)
	req.do("PUT", "/api/v1/portal/requests/"+key, map[string]any{"title": "  ", "data": body["data"]}, http.StatusUnprocessableEntity)
	req.do("PUT", "/api/v1/portal/requests/"+key, body, http.StatusOK)
	pr = portalReq(req, key)
	if pr["title"] != "Cruscotto vendite e volumi" || !strings.Contains(pr["description"].(string), "12.000") {
		t.Fatalf("modifiche salvate: %v / %v", pr["title"], pr["description"])
	}
	if sp := sponsorOf(key); len(sp) != 1 || sp[0] != "Marta Unità" {
		t.Fatalf("sponsor cambiato dal richiedente: %v", sp)
	}
	// Reinviata: niente più modifica né «tornata da te» (l'ultimo passaggio l'ha fatto il richiedente).
	req.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Inviata"}, http.StatusOK)
	pr = portalReq(req, key)
	if pr["edit"] != nil || pr["returned"] != nil {
		t.Fatalf("dopo il nuovo invio: %v %v", pr["edit"], pr["returned"])
	}
	req.do("PUT", "/api/v1/portal/requests/"+key, body, http.StatusUnprocessableEntity)

	// --- La respinta mostra la motivazione ---------------------------------------------------
	man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Triage"}, http.StatusOK)
	man.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": "Respinta", "comment": "Il cruscotto esiste già nel BI."}, http.StatusOK)
	pr = portalReq(req, key)
	ret = obj(pr["returned"])
	if ret["kind"] != "outcome" || ret["comment"] != "Il cruscotto esiste già nel BI." || pr["edit"] != nil {
		t.Fatalf("motivazione della respinta: %v", pr["returned"])
	}
	if strings.Contains(pr["text"].(string), "commenti") {
		t.Fatalf("il testo della respinta rimanda ancora ai commenti: %v", pr["text"])
	}
}
