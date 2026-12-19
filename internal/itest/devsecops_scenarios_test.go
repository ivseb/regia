//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/devsecops/scenarios"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Gli scenari d'esempio passano dagli eventi delle pipeline, e i pannelli DevSecOps raccontano le situazioni per
// cui sono stati scritti. Caricarli due volte dà lo stesso risultato.
func TestDevsecopsScenarios(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "scenari-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Scenari", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	arch, dso := architecture.Register(eng), devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: arch, Risk: risk.Register(eng, ap), Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	for range 2 {
		if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, admin string) error {
			_, err := scenarios.Load(ctx, tx, dso, arch, admin, time.Now())
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	list := func(v any) []map[string]any {
		out := []map[string]any{}
		for _, x := range v.([]any) {
			out = append(out, x.(map[string]any))
		}
		return out
	}
	get := func(path string) map[string]any {
		t.Helper()
		v := admin.do("GET", "/api/v1/devsecops/"+path, nil, http.StatusOK)
		if dir := os.Getenv("REGIA_TEST_DUMP"); dir != "" {
			_ = os.WriteFile(filepath.Join(dir, strings.NewReplacer("/", "-", "?", "-", "=", "-").Replace(path)+".json"), []byte(jsonString(v)), 0o600)
		}
		return v
	}
	decisions, dev, updates, rel := get("decisions"), get("development"), get("development/updates"), get("release-board")
	ivs, matrix, signals := get("interventions"), get("env-matrix"), get("signals")
	journeys := get("journeys?application=" + appRef(t, matrix, "App corrieri"))

	// Da decidere.
	want := map[string]string{"magazzino-core": "late_release,failed", "app-corrieri": "secret", "fatturazione": "vendor", "portale-partner": "waiting,temporary",
		"motore-tariffe": "hotfix", "api-spedizioni": "blocked", "web-spedizioni": "new_vulns,ready"}
	got := map[string][]string{}
	for _, x := range list(decisions["items"]) {
		got[x["service"].(string)] = append(got[x["service"].(string)], x["code"].(string))
	}
	for svc, codes := range want {
		for _, c := range strings.Split(codes, ",") {
			if !strings.Contains(","+strings.Join(got[svc], ",")+",", ","+c+",") {
				t.Errorf("%s: manca %q tra le cose da decidere %v", svc, c, got[svc])
			}
		}
	}
	if n, all := decisions["products"].(float64), decisions["total"].(float64); n != 5 || all != 16 {
		t.Errorf("prodotti che chiedono qualcosa: %v su %v", n, all)
	}

	// Sviluppo.
	rows := map[string]map[string]any{}
	for _, s := range list(dev["services"]) {
		for _, b := range list(s["branches"]) {
			rows[s["name"].(string)+" "+b["ref"].(string)] = b
		}
	}
	attention := func(k string) string {
		a, _ := rows[k]["attention"].(map[string]any)
		if a == nil {
			return ""
		}
		return a["code"].(string)
	}
	for k, code := range map[string]string{"web-spedizioni develop": "", "web-spedizioni linea-3.5": "", "web-spedizioni feature/ritiro-serale": "new_vulns", "web-spedizioni renovate/vite-8": "ready",
		"api-spedizioni renovate/libreria-token-5": "blocked", "motore-tariffe hotfix/arrotondamento": "hotfix", "portale-partner feature/listini": "review",
		"magazzino-core trunk": "failed", "magazzino-core correzioni-inventario": "never_ran", "app-corrieri firma-cliente": ""} {
		if rows[k] == nil {
			t.Errorf("manca la riga %s", k)
		} else if attention(k) != code {
			t.Errorf("%s: attenzione %q, attesa %q", k, attention(k), code)
		}
	}
	if rows["web-spedizioni prova-mappe"] != nil || dev["stale"].(float64) != 1 || dev["closed"].(float64) != 2 {
		t.Errorf("rami fuori dalla vista: fermi %v, chiusi %v", dev["stale"], dev["closed"])
	}
	if p := rows["web-spedizioni feature/ritiro-serale"]["pipeline"].(map[string]any); p["state"] != "running" || p["step"].(float64) != 4 || p["total"].(float64) != 5 {
		t.Errorf("pipeline in corso: %s", jsonString(p))
	}
	if v := rows["web-spedizioni develop"]["vulns"].(map[string]any); v["fixed"].(float64) != 5 || v["added"].(float64) != 0 || v["base"] != "production" {
		t.Errorf("confronto di develop: %s", jsonString(v))
	}
	if len(list(updates["items"])) != 6 {
		t.Errorf("aggiornamenti: %s", jsonString(updates["items"]))
	}

	// Rilasci.
	groups := map[string]map[string]any{}
	for _, g := range list(rel["groups"]) {
		groups[g["title"].(string)] = g
	}
	missing := func(title string) string {
		out := []string{}
		if groups[title] == nil {
			return "(manca il rilascio)"
		}
		for _, m := range list(groups[title]["missing"]) {
			out = append(out, m["code"].(string))
		}
		return strings.Join(out, ",")
	}
	if g := groups["Tariffe di Natale"]; g == nil || len(list(g["components"])) != 3 || g["provisional"] != true || missing("Tariffe di Natale") != "hotfix,provisional,tests,approval" {
		t.Errorf("Tariffe di Natale: %s", jsonString(g))
	}
	if g := groups["Portale partner 5.2"]; g == nil || g["certified_at"] == nil || missing("Portale partner 5.2") != "install" {
		t.Errorf("Portale partner: %s", jsonString(g))
	}
	if len(list(rel["certifications"])) != 4 {
		t.Errorf("certificazioni: %s", jsonString(rel["certifications"]))
	}

	// Vulnerabilità.
	states := map[string]int{}
	for _, x := range list(ivs["items"]) {
		states[x["service"].(string)+" "+x["state"].(string)+" "+x["kind"].(string)] += int(x["count"].(float64))
	}
	for k, n := range map[string]int{"fatturazione todo vendor": 17, "api-spedizioni todo library": 1, "app-corrieri todo secret": 1, "portale-partner todo config": 1,
		"magazzino-core ready version": 10, "api-spedizioni ready version": 7, "web-spedizioni ready version": 5, "motore-tariffe ready version": 3, "portale-partner ready version": 3,
		"app-corrieri ready version": 2, "magazzino-core decided decision": 2} {
		if states[k] != n {
			t.Errorf("%s: %d, attese %d", k, states[k], n)
		}
	}

	// Ambienti.
	cell := func(svc, env string) map[string]any {
		for _, a := range list(matrix["apps"]) {
			for _, s := range list(a["services"]) {
				if s["name"] == svc {
					c, _ := s["cells"].(map[string]any)[env].(map[string]any)
					return c
				}
			}
		}
		return nil
	}
	if c := cell("portale-partner", "produzione-estero"); c["version"] != "5.1.0" || c["waiting"].(map[string]any)["version"] != "5.2.0" {
		t.Errorf("produzione-estero: %s", jsonString(c))
	}
	if c := cell("motore-tariffe", "produzione"); c["hotfix"] != "hotfix/arrotondamento" {
		t.Errorf("motore-tariffe in produzione: %s", jsonString(c))
	}
	if c := cell("web-spedizioni", "produzione"); c["behind"] != "preproduzione" || c["health"] != "healthy" || c["source"] != "gitops" {
		t.Errorf("web-spedizioni in produzione: %s", jsonString(c))
	}
	if tmp := list(matrix["temporary"]); len(tmp) != 2 || tmp[1]["forgotten"] != "branch" {
		t.Errorf("ambienti temporanei: %s", jsonString(matrix["temporary"]))
	}

	// Il percorso dichiarato, con lo store, e che cosa arriva.
	if j := list(journeys["items"]); len(j) != 1 || j[0]["declared"] != true || len(list(j[0]["stages"])) != 4 || list(j[0]["stages"])[2]["waiting"] != true {
		t.Errorf("percorso di app-corrieri: %s", jsonString(journeys))
	}
	for _, s := range list(signals["items"]) {
		if s["service"] == "fatturazione" && (s["branches"].(map[string]any)["state"] != "none" || s["scans"].(map[string]any)["state"] != "ok") ||
			s["service"] == "magazzino-core" && s["findings"].(map[string]any)["state"] != "missing" {
			t.Errorf("che cosa arriva: %s", jsonString(s))
		}
	}
}

// Le azioni nuove partono dai pannelli: unire e preparare un rilascio hanno il permesso a parte, e si unisce solo
// con i controlli riusciti.
func TestDevsecopsPanelActions(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "azioni-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Azioni", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
	}
	for _, m := range [][2]string{{"lead", "editor"}, {"collega", "editor"}, {"sic", "security_ops"}, {"ril", "release_manager"}} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: m[0] + "@" + slug + ".test", Name: m[0], Password: testPassword, Roles: []string{m[1]}}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	arch, dso := architecture.Register(eng), devsecops.Register(eng, nil)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: arch, Risk: risk.Register(eng, ap), Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, admin string) error {
		_, err := scenarios.Load(ctx, tx, dso, arch, admin, time.Now())
		return err
	}); err != nil {
		t.Fatal(err)
	}
	u := func(n string) *user { return login(t, srv.URL, n+"@"+slug+".test", testPassword) }
	admin, lead, mate, sic, rel := u("admin"), u("lead"), u("collega"), u("sic"), u("ril")
	// lead guida il Team Canali, mate ne fa parte.
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		if _, err := tx.Exec(ctx, "update org_units set manager_id = $1 where tenant_id = app_tenant() and kind = 'team' and name = 'Team Canali'", lead.member); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "insert into unit_members (tenant_id, unit_id, member_id) select tenant_id, id, $1 from org_units where tenant_id = app_tenant() and kind = 'team' and name = 'Team Canali'", mate.member)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	const O = "/api/v1/devsecops/ops"
	id := map[string]string{}
	for _, s := range admin.do("GET", "/api/v1/devsecops/signals", nil, http.StatusOK)["items"].([]any) {
		m := s.(map[string]any)
		id[m["service"].(string)] = m["service_id"].(string)
	}
	ready := func(x *user, svc string) string {
		l, _ := x.do("GET", O+"/ready", nil, http.StatusOK)["services"].(map[string]any)[id[svc]].([]any)
		out := []string{}
		for _, k := range l {
			out = append(out, k.(string))
		}
		return strings.Join(out, ",")
	}
	if got := ready(admin, "web-spedizioni"); got != "" {
		t.Fatalf("senza azioni configurate: %s", got)
	}
	for _, k := range []string{"rerun", "rebuild_image", "close_update", "merge_update", "prepare_release", "remove_environment"} {
		a := admin.do("POST", O+"/catalog", map[string]any{"kind": k, "engine": "simulated", "workflow": "regia-azioni.yml", "ref": "main", "trigger_token": "finto"}, http.StatusCreated)
		a = admin.do("POST", O+"/catalog/"+a["id"].(string)+"/check", nil, http.StatusOK)
		admin.do("POST", O+"/catalog/"+a["id"].(string)+"/approve", map[string]any{"sha": a["files"].([]any)[0].(map[string]any)["sha"], "note": "prova"}, http.StatusOK)
	}
	const team, all = "close_update,rebuild_image,remove_environment,rerun", "close_update,merge_update,prepare_release,rebuild_image,remove_environment,rerun"
	for _, c := range []struct {
		who  string
		x    *user
		svc  string
		want string
	}{{"admin", admin, "web-spedizioni", all}, {"responsabile", lead, "web-spedizioni", all}, {"collega", mate, "web-spedizioni", team}, {"sicurezza", sic, "web-spedizioni", team},
		{"rilasci", rel, "web-spedizioni", "merge_update,prepare_release"}, {"responsabile di un altro team", lead, "magazzino-core", ""}, {"senza repository", admin, "contabilita", ""}} {
		if got := ready(c.x, c.svc); got != c.want {
			t.Errorf("%s su %s: %q, atteso %q", c.who, c.svc, got, c.want)
		}
	}
	ask := func(x *user, want int, body map[string]any) map[string]any {
		t.Helper()
		return x.do("POST", O+"/requests", body, want)
	}
	web, api := "web-spedizioni", "api-spedizioni"
	if r := ask(lead, http.StatusAccepted, map[string]any{"kind": "merge_update", "service": web, "branch": "renovate/vite-8"}); r["status"] != "running" {
		t.Errorf("unire: %s", jsonString(r))
	}
	ask(mate, http.StatusForbidden, map[string]any{"kind": "merge_update", "service": web, "branch": "renovate/vite-8"})
	if r := ask(lead, http.StatusUnprocessableEntity, map[string]any{"kind": "merge_update", "service": api, "branch": "renovate/libreria-token-5"}); r["code"] != "validation.devsecops.ops_checks_not_passed" {
		t.Errorf("unire con le prove fallite: %s", jsonString(r))
	}
	ask(mate, http.StatusAccepted, map[string]any{"kind": "rerun", "service": api, "branch": "renovate/libreria-token-5"})
	if r := ask(mate, http.StatusUnprocessableEntity, map[string]any{"kind": "close_update", "service": web, "branch": "develop"}); r["code"] != "validation.devsecops.ops_no_pull" {
		t.Errorf("chiudere un ramo senza pull request: %s", jsonString(r))
	}
	ask(mate, http.StatusAccepted, map[string]any{"kind": "remove_environment", "service": "portale-partner", "environment": "prova-cassa"})
	for env, code := range map[string]string{"preproduzione": "ops_not_temporary", "produzione": "ops_production"} {
		if r := ask(admin, http.StatusUnprocessableEntity, map[string]any{"kind": "remove_environment", "service": "portale-partner", "environment": env}); r["code"] != "validation.devsecops."+code {
			t.Errorf("spegnere %s: %s", env, jsonString(r))
		}
	}
	ask(rel, http.StatusAccepted, map[string]any{"kind": "prepare_release", "service": web})
	ask(sic, http.StatusForbidden, map[string]any{"kind": "prepare_release", "service": web})
	ask(sic, http.StatusAccepted, map[string]any{"kind": "rebuild_image", "service": "motore-tariffe"})
}

func appRef(t *testing.T, matrix map[string]any, title string) string {
	t.Helper()
	for _, a := range matrix["apps"].([]any) {
		if m := a.(map[string]any); m["title"] == title {
			return m["ref"].(string)
		}
	}
	t.Fatalf("applicazione %s assente: %s", title, jsonString(matrix["apps"]))
	return ""
}
