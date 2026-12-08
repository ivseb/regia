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
	"regia/internal/modules/devsecops"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Il rilascio di un asset: un solo change per più applicazioni, ciascuna con la sua versione (una per servizio, se ne
// ha più d'uno); ciò che resta fuori è scritto; la pipeline aggancia ogni versione alla sua applicazione anche quando
// due escono con lo stesso numero di versione; il pannello dice che cosa manca finché non è arrivato tutto.
func TestRilascioAsset(t *testing.T) {
	d := needDB(t)
	slug := "ras-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision}
	for _, s := range []string{slug, slug + "b"} {
		if _, err := tenant.Create(context.Background(), d, tenant.CreateInput{Slug: s, Name: s, AdminEmail: "admin@" + s + ".test", AdminPassword: testPassword, Provision: prov}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := tenant.AddMember(context.Background(), d, tenant.MemberInput{TenantSlug: slug, Email: "lettore@" + slug + ".test", Name: "Lettore", Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng), Devsecops: devsecops.Register(eng, nil),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})), Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir()})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	reader := login(t, srv.URL, "lettore@"+slug+".test", testPassword)
	other := login(t, srv.URL, "admin@"+slug+"b.test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nNEG;Negozio;alta\nMAG;Magazzino;alta\nPAG;Pagamenti;alta\nLIS;Listini;bassa\nACC;Accessi;alta\nEST;Estranea;bassa\n"}, http.StatusOK)
	asset := admin.do("POST", "/api/v1/architecture/assets", map[string]any{"name": "Vendere"}, http.StatusCreated)
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		rel := "composed_of"
		switch obj(a)["code"] {
		case "EST":
			continue
		case "ACC":
			rel = "uses"
		}
		admin.do("POST", "/api/v1/architecture/assets/"+asset["id"].(string)+"/components", map[string]any{"application_id": obj(a)["id"], "relation": rel}, http.StatusNoContent)
	}
	assetKey := obj(list(admin.do("GET", "/api/v1/architecture/assets", nil, http.StatusOK)["items"])[0])["key"].(string)
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(service, app, path string, body map[string]any) {
		t.Helper()
		body["format"], body["service"] = "regia.devsecops/v1", map[string]any{"name": service, "application": app}
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	at := func(days float64) string {
		return time.Now().UTC().Add(-time.Duration(days * 24 * float64(time.Hour))).Format(time.RFC3339)
	}
	release := func(service, app, version string, days float64, change string) {
		t.Helper()
		push(service, app, "releases", map[string]any{"version": version, "at": at(days), "change_number": change})
	}
	deploy := func(service, app, version string, days float64) {
		t.Helper()
		push(service, app, "deployments", map[string]any{"environment": "prod", "version": version, "status": "succeeded", "source": "gitops", "external_ref": service + version, "at": at(days)})
	}
	for svc, app := range map[string]string{"neg-web": "NEG", "neg-api": "NEG", "mag": "MAG", "pag": "PAG", "lis": "LIS", "acc": "ACC"} {
		release(svc, app, "1.0.0", 30, "")
		deploy(svc, app, "1.0.0", 29)
	}
	release("neg-web", "NEG", "2.1.0", 1, "") // pronta, senza change

	// --- La finestra: una riga per servizio del Negozio, una per le altre; la versione pronta è proposta.
	const base = "/api/v1/devsecops/asset-releases"
	reader.do("GET", base+"/form?asset="+assetKey, nil, http.StatusForbidden)
	other.do("GET", base+"/form?asset="+asset["id"].(string), nil, http.StatusUnprocessableEntity)
	form := admin.do("GET", base+"/form?asset="+assetKey, nil, http.StatusOK)
	row := func(f map[string]any, name string) map[string]any {
		for _, r := range list(f["rows"]) {
			if obj(r)["service"] == name || obj(r)["service"] == "" && obj(r)["code"] == name {
				return obj(r)
			}
		}
		t.Fatalf("riga %s: %s", name, jsonString(f))
		return nil
	}
	if len(list(form["rows"])) != 6 || form["environment"] != "prod" || row(form, "neg-web")["proposed"] != "2.1.0" || row(form, "neg-web")["running"] != "1.0.0" ||
		row(form, "neg-api")["proposed"] != "" || row(form, "MAG")["running"] != "1.0.0" || row(form, "ACC")["shared"] != true || row(form, "MAG")["shared"] != false {
		t.Fatalf("finestra: %s", jsonString(form))
	}

	// --- Pianificare: servono change, versione e almeno una voce; ciò che non è dell'asset non entra.
	item := func(app, svc, v string) map[string]any {
		return map[string]any{"application": app, "service": svc, "version": v}
	}
	in := func(items ...any) map[string]any {
		return map[string]any{"asset": assetKey, "change": "chg-77", "planned_for": "2027-01-20", "items": items}
	}
	code := func(body map[string]any, want string) {
		t.Helper()
		if r := admin.do("POST", base, body, http.StatusUnprocessableEntity); r["code"] != want {
			t.Fatalf("atteso %s: %v", want, r)
		}
	}
	reader.do("POST", base, in(item("MAG", "", "2.0.0")), http.StatusForbidden)
	code(map[string]any{"asset": assetKey, "items": []any{item("MAG", "", "2.0.0")}}, "validation.required")
	code(in(), "validation.devsecops.asset_release_empty")
	code(in(item("MAG", "", " ")), "validation.devsecops.asset_version_required")
	code(in(item("EST", "", "1.0")), "validation.devsecops.not_in_asset")
	// Il Magazzino era già stato pianificato da solo: entra nel rilascio invece di essere un doppione.
	single := obj(admin.do("POST", "/api/v1/devsecops/release-plans", map[string]any{"version": "2.0.0", "application": "MAG"}, http.StatusCreated)["plan"])["id"]
	f := admin.do("POST", base, in(item("NEG", "neg-web", "2.1.0"), item("NEG", "neg-api", "2.0.0"), item("MAG", "", "2.0.0"), item("PAG", "", "2.0.0")), http.StatusCreated)
	id, change := f["id"].(string), f["change_id"].(string)
	if f["change"] != "CHG-77" || f["planned_for"] != "2027-01-20" || row(f, "neg-web")["status"] != "released" || row(f, "MAG")["status"] != "planned" || row(f, "LIS")["status"] != "" {
		t.Fatalf("rilascio pianificato: %s", jsonString(f))
	}
	code(in(item("MAG", "", "3.0.0")), "validation.devsecops.asset_release_duplicate")
	if p := obj(admin.do("GET", "/api/v1/devsecops/releases/"+single.(string), nil, http.StatusOK)["plan"]); obj(p["asset"])["title"] != "Vendere" || obj(p["change"])["number"] != "CHG-77" {
		t.Fatalf("il piano di prima è entrato: %v", p)
	}

	// --- Nel pannello è un rilascio solo: un componente arrivato, tre attesi, i Listini fuori; niente righe doppie.
	group := func() map[string]any {
		t.Helper()
		b := admin.do("GET", "/api/v1/devsecops/release-board", nil, http.StatusOK)
		if len(list(b["plans"])) != 0 {
			t.Fatalf("piani sciolti: %v", b["plans"])
		}
		for _, g := range list(b["groups"]) {
			if obj(g)["key"] == change {
				return obj(g)
			}
		}
		t.Fatalf("rilascio assente: %s", jsonString(b["groups"]))
		return nil
	}
	missing := func(g map[string]any, code string) string {
		for _, m := range list(g["missing"]) {
			if obj(m)["code"] == code {
				return jsonString(obj(m)["names"])
			}
		}
		return ""
	}
	g := group()
	assets := list(g["assets"])
	if g["title"] != "Vendere" || len(list(g["components"])) != 1 || len(list(g["expected"])) != 3 || len(assets) != 1 || g["done"] != false ||
		missing(g, "expected") != `["Magazzino","Pagamenti","neg-api"]` || obj(list(g["phases"])[0])["done"] != 0.25 || !strings.HasPrefix(g["planned_for"].(string), "2027-01-20") {
		t.Fatalf("rilascio nel pannello: %s", jsonString(g))
	}
	if out := list(obj(assets[0])["excluded"]); len(out) != 1 || obj(out[0])["name"] != "Listini" {
		t.Fatalf("fuori di proposito: %v", out)
	}

	// --- Modificare: la data, una versione e una voce tolta, che finisce tra quelle fuori.
	upd := in(item("NEG", "neg-web", "2.1.0"), item("NEG", "neg-api", "2.2.0"), item("MAG", "", "2.0.0"), item("PAG", "", "2.0.0"), item("ACC", "", "1.1.0"))
	upd["planned_for"] = "2027-01-27"
	reader.do("PUT", base+"/"+id, upd, http.StatusForbidden)
	other.do("PUT", base+"/"+id, upd, http.StatusNotFound)
	f = admin.do("PUT", base+"/"+id, upd, http.StatusOK)
	if f["planned_for"] != "2027-01-27" || row(f, "neg-api")["version"] != "2.2.0" || row(f, "ACC")["status"] != "planned" || row(f, "neg-web")["status"] != "released" {
		t.Fatalf("rilascio modificato: %s", jsonString(f))
	}
	upd["items"], upd["reason"] = list(upd["items"])[:4], "Slitta"
	f = admin.do("PUT", base+"/"+id, upd, http.StatusOK)
	if row(f, "ACC")["status"] != "" {
		t.Fatalf("voce tolta: %s", jsonString(f))
	}

	// --- La pipeline: i Pagamenti arrivano per primi, con la stessa versione del Magazzino e col change. Si agganciano al loro piano.
	release("pag", "PAG", "2.0.0", 0.1, "CHG-77")
	if g = group(); missing(g, "expected") != `["Magazzino","neg-api"]` || len(list(g["components"])) != 2 {
		t.Fatalf("dopo i Pagamenti: %s", jsonString(g))
	}
	// Il Magazzino non dice il change: lo prende dal piano. L'altro servizio del Negozio arriva con una versione diversa dalla prevista.
	release("mag", "MAG", "2.0.0", 0.1, "")
	release("neg-api", "NEG", "2.2.1", 0.1, "CHG-77")
	g = group()
	var planned any
	for _, c := range list(g["components"]) {
		if obj(c)["service"] == "neg-api" {
			planned = obj(c)["planned"]
		}
	}
	if len(list(g["expected"])) != 0 || missing(g, "expected") != "" || len(list(g["components"])) != 4 || planned != "2.2.0" || obj(list(g["phases"])[0])["done"] != float64(1) {
		t.Fatalf("arrivato tutto: %s", jsonString(g))
	}
	for svc, v := range map[string][2]string{"neg-web": {"NEG", "2.1.0"}, "neg-api": {"NEG", "2.2.1"}, "mag": {"MAG", "2.0.0"}, "pag": {"PAG", "2.0.0"}} {
		deploy(svc, v[0], v[1], 0.01)
	}
	if g = group(); g["done"] != true || len(list(g["assets"])) != 1 {
		t.Fatalf("concluso: %s", jsonString(g))
	}

	// --- Un secondo rilascio, di cui non è arrivato niente, è in vista da subito; una voce annullata da sola resta scritta tra quelle fuori.
	in2 := in(item("MAG", "", "3.0.0"), item("LIS", "", "2.0.0"))
	in2["change"] = "CHG-78"
	f = admin.do("POST", base, in2, http.StatusCreated)
	id, change = f["id"].(string), f["change_id"].(string)
	g = group()
	if len(list(g["components"])) != 0 || len(list(g["expected"])) != 2 || obj(list(g["phases"])[0])["done"] != float64(0) || obj(list(g["expected"])[0])["from"] == "" {
		t.Fatalf("rilascio solo pianificato: %s", jsonString(g))
	}
	for _, e := range list(g["expected"]) {
		if obj(e)["name"] == "Listini" {
			admin.do("POST", "/api/v1/devsecops/release-plans/"+obj(e)["plan_id"].(string)+"/cancel", map[string]any{"reason": "Non serve"}, http.StatusOK)
		}
	}
	if g = group(); len(list(g["expected"])) != 1 || !strings.Contains(jsonString(g["assets"]), "Listini") {
		t.Fatalf("voce annullata: %s", jsonString(g))
	}
	// Chi lavora senza dichiarare i rilasci: la versione prevista gira già, quindi non manca.
	deploy("mag", "MAG", "3.0.0", 0.001)
	if g := group(); missing(g, "expected") != "" || g["done"] != true {
		t.Fatalf("installata senza rilascio: %s", jsonString(g))
	}

	// --- Un software di terze parti, che il pannello non segue tra i componenti: atteso, poi pronto, poi installato.
	if _, err := d.Owner.Exec(context.Background(), "update ext_application set origin = 'third_party' where code = 'ACC' and tenant_id = (select id from tenants where slug = $1)", slug); err != nil {
		t.Fatal(err)
	}
	in2["change"], in2["items"] = "CHG-80", []any{item("ACC", "", "5.0"), item("LIS", "", "5.0")}
	change = admin.do("POST", base, in2, http.StatusCreated)["change_id"].(string)
	acc := func() map[string]any {
		t.Helper()
		for _, e := range list(group()["expected"]) {
			if obj(e)["name"] == "Accessi" {
				return obj(e)
			}
		}
		t.Fatal("manca la riga degli Accessi")
		return nil
	}
	if e := acc(); e["arrived"] != false || e["from"] != "1.0.0" {
		t.Fatalf("terze parti, atteso: %v", e)
	}
	release("acc", "ACC", "5.0", 0.001, "CHG-80")
	if e := acc(); e["arrived"] != true || e["installed"] != false || missing(group(), "expected") != `["Listini"]` {
		t.Fatalf("terze parti, pronto: %v", e)
	}
	deploy("acc", "ACC", "5.0", 0)
	if e := acc(); e["installed"] != true {
		t.Fatalf("terze parti, installato: %v", e)
	}

	// --- Annullare tutto, con il motivo.
	in2["change"], in2["items"] = "CHG-79", []any{item("LIS", "", "4.0.0"), item("PAG", "", "4.0.0")}
	id = admin.do("POST", base, in2, http.StatusCreated)["id"].(string)
	admin.do("POST", base+"/"+id+"/cancel", map[string]any{"reason": " "}, http.StatusUnprocessableEntity)
	reader.do("POST", base+"/"+id+"/cancel", map[string]any{"reason": "no"}, http.StatusForbidden)
	admin.do("POST", base+"/"+id+"/cancel", map[string]any{"reason": "Rimandato"}, http.StatusOK)
	if b := admin.do("GET", "/api/v1/devsecops/release-board", nil, http.StatusOK); strings.Contains(jsonString(b), "CHG-79") {
		t.Fatal("il rilascio annullato resta nel pannello")
	}
	admin.do("GET", base+"/form?id="+id, nil, http.StatusNotFound)
	// Da decidere usa gli stessi rilasci, anche quelli di cui non è arrivato niente.
	admin.do("GET", "/api/v1/devsecops/decisions", nil, http.StatusOK)
}
