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
	"regia/internal/modules/finance"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Responsabili della configurazione (docs/development/config-owners.md): chi ha solo
// element.read ma è responsabile di un processo, di un team valutatore, di un catalogo dei
// requisiti, di un iter di approvazione o di un'area configura quello che gli spetta e niente
// altro; la revoca toglie l'accesso; chi amministra continua a poter fare tutto.
type respEnv struct {
	t    *testing.T
	base string
	slug string
	adm  *user
	ids  map[string]string
}

func newRespEnv(t *testing.T, members map[string]tenant.MemberInput) *respEnv {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("resp-"+time.Now().Format("150405.000000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Responsabili", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, finance.Provision}}); err != nil {
		t.Fatal(err)
	}
	e := &respEnv{t: t, slug: slug, ids: map[string]string{}}
	for name, in := range members {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		id, err := tenant.AddMember(ctx, d, in)
		if err != nil {
			t.Fatal(err)
		}
		e.ids[name] = id
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rev := reviews.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Reviews: rev,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	t.Cleanup(srv.Close)
	e.base = srv.URL
	e.adm = e.as("admin")
	return e
}

func (e *respEnv) as(name string) *user {
	return login(e.t, e.base, name+"@"+e.slug+".test", testPassword)
}

// assign assegna un responsabile (persona o gruppo) e restituisce l'id dell'assegnazione.
func (e *respEnv) assign(area, kind, key string, who map[string]any) string {
	e.t.Helper()
	body := map[string]any{"area": area, "kind": kind, "key": key}
	for k, v := range who {
		body[k] = v
	}
	return e.adm.do("POST", "/api/v1/config-owners", body, http.StatusCreated)["id"].(string)
}

func (e *respEnv) revoke(id string) {
	e.t.Helper()
	e.adm.do("DELETE", "/api/v1/config-owners/"+id, nil, http.StatusNoContent)
}

func (e *respEnv) group(name string, members ...string) string {
	e.t.Helper()
	g := e.adm.do("POST", "/api/v1/admin/groups", map[string]any{"name": name}, http.StatusCreated)["id"].(string)
	for _, m := range members {
		e.adm.do("POST", "/api/v1/admin/groups/"+g+"/members", map[string]any{"member_id": e.ids[m]}, http.StatusNoContent)
	}
	return g
}

// viewers prepara i membri di prova: «nome» ha solo il ruolo viewer (element.read), «name:ruolo» un altro ruolo.
func viewers(names ...string) map[string]tenant.MemberInput {
	out := map[string]tenant.MemberInput{}
	for _, n := range names {
		name, role, _ := strings.Cut(n, ":")
		if role == "" {
			role = "viewer"
		}
		out[name] = tenant.MemberInput{Roles: []string{role}}
	}
	return out
}

func asList(v any) []any         { l, _ := v.([]any); return l }
func asObj(v any) map[string]any { m, _ := v.(map[string]any); return m }

func canEditByKey(items any, key string) (bool, bool) {
	for _, it := range asList(items) {
		if o := asObj(it); o["key"] == key {
			return o["can_edit"] == true, true
		}
	}
	return false, false
}

func TestProcessOwners(t *testing.T) {
	e := newRespEnv(t, viewers("uno", "due", "tre", "nessuno", "pa:process_admin"))
	adm := e.adm
	proc := adm.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)
	adm.do("POST", "/api/v1/processes", map[string]any{"key": "altro_processo", "name": "Altro processo", "type": proc["type"], "copy_from": "demand_standard"}, http.StatusCreated)
	uno, due, tre, nessuno, pa := e.as("uno"), e.as("due"), e.as("tre"), e.as("nessuno"), e.as("pa")

	// Prima di ogni delega: chi ha solo element.read non apre niente.
	nessuno.do("GET", "/api/v1/processes", nil, http.StatusForbidden)
	uno.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusForbidden)

	// Solo l'amministratore assegna; i dati sbagliati si rifiutano.
	post := func(u *user, b map[string]any, want int) map[string]any {
		return u.do("POST", "/api/v1/config-owners", b, want)
	}
	post(uno, map[string]any{"area": "processes", "kind": "process", "key": "demand_standard", "member_id": e.ids["uno"]}, http.StatusForbidden)
	post(adm, map[string]any{"area": "processes", "kind": "process", "key": "", "member_id": e.ids["uno"]}, http.StatusUnprocessableEntity)
	post(adm, map[string]any{"area": "processes", "kind": "process", "key": "inesistente", "member_id": e.ids["uno"]}, http.StatusUnprocessableEntity)
	post(adm, map[string]any{"area": "processes", "kind": "review_type", "key": "x", "member_id": e.ids["uno"]}, http.StatusUnprocessableEntity)
	post(adm, map[string]any{"area": "processes", "kind": "process", "key": "demand_standard"}, http.StatusUnprocessableEntity)
	post(adm, map[string]any{"area": "processes", "kind": "process", "key": "demand_standard", "member_id": e.ids["uno"], "group_id": e.ids["due"]}, http.StatusUnprocessableEntity)
	oneOwner := e.assign("processes", "process", "demand_standard", map[string]any{"member_id": e.ids["uno"]})
	post(adm, map[string]any{"area": "processes", "kind": "process", "key": "demand_standard", "member_id": e.ids["uno"]}, http.StatusUnprocessableEntity)

	// Responsabile di un solo processo: lo modifica e lo pubblica, gli altri li vede ma non li apre.
	items := uno.do("GET", "/api/v1/processes", nil, http.StatusOK)["items"]
	if ed, ok := canEditByKey(items, "demand_standard"); !ok || !ed {
		t.Fatalf("il responsabile deve poter modificare il suo processo: %v", items)
	}
	if ed, ok := canEditByKey(items, "altro_processo"); !ok || ed {
		t.Fatalf("l'altro processo compare nell'elenco ma non è modificabile: %v", items)
	}
	uno.do("GET", "/api/v1/processes/altro_processo", nil, http.StatusForbidden)
	uno.do("GET", "/api/v1/processes/altro_processo/export", nil, http.StatusForbidden)
	cur := uno.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)
	if cur["can_edit"] != true {
		t.Fatalf("dettaglio senza can_edit: %v", cur["can_edit"])
	}
	def := asObj(cur["current"])
	asObj(asList(def["phases"])[0])["description"] = "Scritta dal responsabile"
	uno.do("PUT", "/api/v1/processes/demand_standard/draft", map[string]any{"definition": def, "notes": "Responsabile"}, http.StatusOK)
	// Quattro occhi: il processo ha passi di approvazione; il responsabile propone la pubblicazione e
	// la mette in vigore un altro responsabile dei processi (pa), non lui.
	pubProp := uno.do("POST", "/api/v1/processes/demand_standard/publish", map[string]any{"notes": "Responsabile"}, http.StatusAccepted)
	uno.do("POST", "/api/v1/config-proposals/"+pubProp["proposal_id"].(string)+"/approve", nil, http.StatusForbidden)
	pa.do("POST", "/api/v1/config-proposals/"+pubProp["proposal_id"].(string)+"/approve", nil, http.StatusOK)
	uno.do("PATCH", "/api/v1/processes/demand_standard", map[string]any{"description": "Descritta dal responsabile"}, http.StatusOK)
	uno.do("GET", "/api/v1/process-catalog", nil, http.StatusOK)
	other := adm.do("GET", "/api/v1/processes/altro_processo", nil, http.StatusOK)
	odef := asObj(other["current"])
	if odef == nil {
		odef = asObj(other["draft"])
	}
	uno.do("PUT", "/api/v1/processes/altro_processo/draft", map[string]any{"definition": odef, "notes": "no"}, http.StatusForbidden)
	uno.do("POST", "/api/v1/processes/altro_processo/publish", map[string]any{"notes": "no"}, http.StatusForbidden)
	uno.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "no"}, http.StatusForbidden)
	uno.do("DELETE", "/api/v1/processes/altro_processo/draft", nil, http.StatusForbidden)
	uno.do("POST", "/api/v1/processes/altro_processo/check", map[string]any{"definition": odef}, http.StatusForbidden)
	uno.do("PUT", "/api/v1/automation/settings", map[string]any{"enabled": true, "run_hour": 8, "max_per_run": 100}, http.StatusForbidden)
	uno.do("POST", "/api/v1/processes", map[string]any{"key": "nuovo", "name": "Nuovo", "type": proc["type"]}, http.StatusForbidden)

	// Cosa gestisce, per l'interfaccia.
	mine := uno.do("GET", "/api/v1/me/config", nil, http.StatusOK)
	if a := asList(mine["areas"]); len(a) != 1 || asObj(a[0])["area"] != "processes" || asObj(a[0])["all"] != false ||
		asObj(asList(asObj(a[0])["objects"])[0])["key"] != "demand_standard" {
		t.Fatalf("le mie aree: %v", mine)
	}
	if a := asList(nessuno.do("GET", "/api/v1/me/config", nil, http.StatusOK)["areas"]); len(a) != 0 {
		t.Fatalf("chi non gestisce niente: %v", a)
	}

	// Responsabile tramite gruppo: tutti i suoi membri, nessun altro.
	g := e.group("Responsabili dei processi", "due", "tre")
	gOwner := e.assign("processes", "process", "altro_processo", map[string]any{"group_id": g})
	for _, u := range []*user{due, tre} {
		u.do("GET", "/api/v1/processes/altro_processo", nil, http.StatusOK)
		u.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "dal gruppo"}, http.StatusOK)
		u.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusForbidden)
	}
	nessuno.do("GET", "/api/v1/processes/altro_processo", nil, http.StatusForbidden)
	owners := adm.do("GET", "/api/v1/config-owners?area=processes&kind=process&key=altro_processo", nil, http.StatusOK)["items"]
	if o := asList(owners); len(o) != 1 || asObj(o[0])["group"] != "Responsabili dei processi" || asObj(o[0])["people"] != 2.0 {
		t.Fatalf("responsabili dell'oggetto: %v", owners)
	}

	// Revoca: l'accesso sparisce.
	e.revoke(gOwner)
	due.do("GET", "/api/v1/processes/altro_processo", nil, http.StatusForbidden)
	due.do("GET", "/api/v1/processes", nil, http.StatusForbidden)
	e.revoke(oneOwner)
	uno.do("PATCH", "/api/v1/processes/demand_standard", map[string]any{"description": "dopo la revoca"}, http.StatusForbidden)
	var audits int
	if err := testDB.Owner.QueryRow(context.Background(), `select count(*) from audit_log where action in ('role.assign', 'role.unassign')`).Scan(&audits); err != nil || audits < 4 {
		t.Fatalf("audit di assegnazioni e revoche: %d %v", audits, err)
	}

	// Responsabile di tutta l'area: crea ed elenca tutto.
	e.assign("processes", "", "", map[string]any{"member_id": e.ids["uno"]})
	items = uno.do("GET", "/api/v1/processes", nil, http.StatusOK)["items"]
	if a, _ := canEditByKey(items, "altro_processo"); !a {
		t.Fatalf("responsabile dell'area: tutto modificabile: %v", items)
	}

	// L'amministratore e chi ha process.admin fanno tutto, come prima.
	for _, u := range []*user{adm, pa} {
		items := u.do("GET", "/api/v1/processes", nil, http.StatusOK)["items"]
		for _, k := range []string{"demand_standard", "altro_processo"} {
			if a, ok := canEditByKey(items, k); !ok || !a {
				t.Fatalf("amministratore: %s deve essere modificabile: %v", k, items)
			}
		}
		u.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "amministratore"}, http.StatusOK)
	}
}

func TestAssessmentOwners(t *testing.T) {
	e := newRespEnv(t, viewers("lead1", "lead2", "altro", "pa:process_admin"))
	adm := e.adm
	g1, g2 := e.group("Team uno", "lead1"), e.group("Team due", "lead2")
	tpl := func(name string) map[string]any {
		return map[string]any{"name": name, "sections": []any{map[string]any{"key": "generale", "title": "Generale", "questions": []any{
			map[string]any{"key": "mfa", "label": "MFA attiva?", "type": "yes_no", "required": true}}}}}
	}
	for _, k := range []string{"quest_uno", "quest_due"} {
		adm.do("PUT", "/api/v1/review-config/templates/"+k+"/draft", map[string]any{"definition": tpl(k)}, http.StatusOK)
		adm.do("POST", "/api/v1/review-config/templates/"+k+"/publish", map[string]any{}, http.StatusOK)
	}
	adm.do("POST", "/api/v1/review-config/teams", map[string]any{"key": "team_uno", "name": "Team uno", "group_id": g1, "lead_id": e.ids["lead1"]}, http.StatusCreated)
	adm.do("POST", "/api/v1/review-config/teams", map[string]any{"key": "team_due", "name": "Team due", "group_id": g2, "lead_id": e.ids["lead2"]}, http.StatusCreated)
	ty := func(key, team, template string) string {
		return adm.do("POST", "/api/v1/review-config/types", map[string]any{"key": key, "name": key, "team": team, "scope": "request", "template_key": template}, http.StatusCreated)["id"].(string)
	}
	ty1, ty2 := ty("tipo_uno", "team_uno", "quest_uno"), ty("tipo_due", "team_due", "quest_due")
	lead1, lead2, altro, pa := e.as("lead1"), e.as("lead2"), e.as("altro"), e.as("pa")

	// Il responsabile del team modifica e pubblica il modello e il tipo del suo team, non quelli dell'altro.
	lead1.do("PUT", "/api/v1/review-config/templates/quest_uno/draft", map[string]any{"definition": tpl("Modello uno rivisto"), "notes": "lead"}, http.StatusOK)
	lead1.do("POST", "/api/v1/review-config/templates/quest_uno/publish", map[string]any{"notes": "lead"}, http.StatusOK)
	lead1.do("PUT", "/api/v1/review-config/templates/quest_due/draft", map[string]any{"definition": tpl("x")}, http.StatusForbidden)
	lead1.do("POST", "/api/v1/review-config/templates/quest_due/publish", map[string]any{}, http.StatusForbidden)
	lead1.do("DELETE", "/api/v1/review-config/templates/quest_due/draft", nil, http.StatusForbidden)
	lead1.do("PUT", "/api/v1/review-config/templates/quest_nuovo/draft", map[string]any{"definition": tpl("n")}, http.StatusForbidden)
	lead1.do("PATCH", "/api/v1/review-config/types/"+ty1, map[string]any{"description": "dal responsabile"}, http.StatusOK)
	lead1.do("PATCH", "/api/v1/review-config/types/"+ty2, map[string]any{"description": "no"}, http.StatusForbidden)
	lead1.do("PATCH", "/api/v1/review-config/types/"+ty1, map[string]any{"team": "team_due"}, http.StatusForbidden)
	lead1.do("POST", "/api/v1/review-config/types", map[string]any{"key": "tipo_altro", "name": "x", "team": "team_due", "scope": "request", "template_key": "quest_uno"}, http.StatusForbidden)
	lead1.do("PATCH", "/api/v1/review-config/teams/team_uno", map[string]any{"sla_days": 3}, http.StatusForbidden)
	lead1.do("POST", "/api/v1/review-config/teams", map[string]any{"key": "t3", "name": "t3", "group_id": g1}, http.StatusForbidden)
	lead1.do("POST", "/api/v1/review-config/types", map[string]any{"key": "tipo_nuovo", "name": "Nuovo", "team": "team_uno", "scope": "request", "template_key": "quest_uno"}, http.StatusCreated)
	lead2.do("PUT", "/api/v1/review-config/templates/quest_uno/draft", map[string]any{"definition": tpl("x")}, http.StatusForbidden)

	// Elenco con can_edit per oggetto.
	cfg := lead1.do("GET", "/api/v1/review-config", nil, http.StatusOK)
	if cfg["can_edit"] != false {
		t.Fatalf("il responsabile di un team non configura tutta l'area: %v", cfg["can_edit"])
	}
	for _, c := range []struct {
		list, key string
		want      bool
	}{{"templates", "quest_uno", true}, {"templates", "quest_due", false}, {"types", "tipo_uno", true}, {"types", "tipo_due", false}} {
		if got, ok := canEditByKey(cfg[c.list], c.key); !ok || got != c.want {
			t.Fatalf("%s/%s: can_edit %v, atteso %v", c.list, c.key, got, c.want)
		}
	}
	// Per l'interfaccia: cosa gestisce.
	mine := asList(lead1.do("GET", "/api/v1/me/config", nil, http.StatusOK)["areas"])
	if len(mine) != 1 || asObj(mine[0])["area"] != "reviews" {
		t.Fatalf("le mie aree: %v", mine)
	}
	// Lo gestisce: il responsabile del team compare tra i responsabili.
	ow := asList(adm.do("GET", "/api/v1/config-owners?area=reviews&kind=review_template&key=quest_uno", nil, http.StatusOK)["items"])
	if len(ow) != 1 || asObj(ow[0])["member"] != "lead1" || asObj(ow[0])["implicit"] != true {
		t.Fatalf("responsabile implicito del modello: %v", ow)
	}
	// Chi non è responsabile di niente non entra; chi ha process.admin sì.
	altro.do("PUT", "/api/v1/review-config/templates/quest_uno/draft", map[string]any{"definition": tpl("x")}, http.StatusForbidden)
	pa.do("PUT", "/api/v1/review-config/templates/quest_due/draft", map[string]any{"definition": tpl("x")}, http.StatusOK)
	if got, _ := canEditByKey(pa.do("GET", "/api/v1/review-config", nil, http.StatusOK)["templates"], "quest_uno"); !got {
		t.Fatal("process.admin modifica tutti i modelli")
	}

	// Una delega sul tipo di valutazione data a una persona a parte.
	o := e.assign("reviews", "review_type", "tipo_due", map[string]any{"member_id": e.ids["altro"]})
	altro.do("PATCH", "/api/v1/review-config/types/"+ty2, map[string]any{"description": "delegato"}, http.StatusOK)
	altro.do("PATCH", "/api/v1/review-config/types/"+ty1, map[string]any{"description": "no"}, http.StatusForbidden)
	e.revoke(o)
	altro.do("PATCH", "/api/v1/review-config/types/"+ty2, map[string]any{"description": "dopo la revoca"}, http.StatusForbidden)
}

func TestDevsecopsRequirementOwners(t *testing.T) {
	e := newRespEnv(t, viewers("cat", "dso", "nessuno", "pa:process_admin"))
	adm := e.adm
	cfg := adm.do("GET", "/api/v1/requirement-config", nil, http.StatusOK)
	first := asObj(asList(cfg["catalogs"])[0])["key"].(string)
	def := asObj(asObj(adm.do("GET", "/api/v1/requirement-config/catalogs/"+first, nil, http.StatusOK)["current"])["definition"])
	for _, k := range []string{"cat_a", "cat_b"} {
		adm.do("PUT", "/api/v1/requirement-config/catalogs/"+k+"/draft", map[string]any{"definition": def}, http.StatusOK)
		adm.do("POST", "/api/v1/requirement-config/catalogs/"+k+"/publish", map[string]any{}, http.StatusOK)
	}
	cat, dso, nessuno, pa := e.as("cat"), e.as("dso"), e.as("nessuno"), e.as("pa")
	nessuno.do("PUT", "/api/v1/requirement-config/catalogs/cat_a/draft", map[string]any{"definition": def}, http.StatusForbidden)
	o := e.assign("requirements", "requirements_catalog", "cat_a", map[string]any{"member_id": e.ids["cat"]})
	cat.do("PUT", "/api/v1/requirement-config/catalogs/cat_a/draft", map[string]any{"definition": def}, http.StatusOK)
	cat.do("POST", "/api/v1/requirement-config/catalogs/cat_a/publish", map[string]any{"notes": "dal responsabile"}, http.StatusOK)
	cat.do("PUT", "/api/v1/requirement-config/catalogs/cat_b/draft", map[string]any{"definition": def}, http.StatusForbidden)
	cat.do("POST", "/api/v1/requirement-config/catalogs/cat_b/publish", map[string]any{}, http.StatusForbidden)
	cat.do("POST", "/api/v1/requirement-config/catalogs/validate", map[string]any{"definition": def}, http.StatusOK)
	got := cat.do("GET", "/api/v1/requirement-config", nil, http.StatusOK)
	if got["can_edit"] != false {
		t.Fatalf("il responsabile di un catalogo non configura le impostazioni: %v", got["can_edit"])
	}
	if a, _ := canEditByKey(got["catalogs"], "cat_a"); !a {
		t.Fatal("cat_a deve essere modificabile dal suo responsabile")
	}
	if b, _ := canEditByKey(got["catalogs"], "cat_b"); b {
		t.Fatal("cat_b non è del responsabile di cat_a")
	}
	if cat.do("GET", "/api/v1/requirement-config/catalogs/cat_a", nil, http.StatusOK)["can_edit"] != true {
		t.Fatal("dettaglio senza can_edit")
	}
	e.revoke(o)
	cat.do("PUT", "/api/v1/requirement-config/catalogs/cat_a/draft", map[string]any{"definition": def}, http.StatusForbidden)
	if b, _ := canEditByKey(pa.do("GET", "/api/v1/requirement-config", nil, http.StatusOK)["catalogs"], "cat_b"); !b {
		t.Fatal("process.admin modifica tutti i cataloghi")
	}

	// DevSecOps: responsabile dell'area intera, senza ruoli di architettura.
	perms := func(u *user) []string {
		out := []string{}
		active, _ := u.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"].(map[string]any)
		for _, p := range active["permissions"].([]any) {
			out = append(out, p.(string))
		}
		return out
	}
	settings := adm.do("GET", "/api/v1/devsecops/dora/settings", nil, http.StatusOK)
	dso.do("PUT", "/api/v1/devsecops/dora/settings", settings, http.StatusForbidden)
	d := e.assign("devsecops", "", "", map[string]any{"member_id": e.ids["dso"]})
	dso.do("PUT", "/api/v1/devsecops/dora/settings", settings, http.StatusOK)
	if p := perms(dso); !slices.Contains(p, "devsecops.admin") || slices.Contains(p, "architecture.write") {
		t.Fatalf("permessi del responsabile DevSecOps: %v", p)
	}
	e.revoke(d)
	dso.do("PUT", "/api/v1/devsecops/dora/settings", settings, http.StatusForbidden)
	// Un'area non ammette oggetti che non ha.
	adm.do("POST", "/api/v1/config-owners", map[string]any{"area": "devsecops", "kind": "process", "key": "x", "member_id": e.ids["dso"]}, http.StatusUnprocessableEntity)
}

// Un responsabile della configurazione è un incarico come gli altri: per sé, per gruppo o per unità; se è
// scaduto o revocato non vale più (e resta nella storia); chi amministra passa sempre.
func TestConfigManagerIsAssignment(t *testing.T) {
	e := newRespEnv(t, viewers("uno", "due", "tre", "quattro", "nessuno"))
	adm := e.adm
	proc := adm.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)
	adm.do("POST", "/api/v1/processes", map[string]any{"key": "altro_processo", "name": "Altro processo", "type": proc["type"], "copy_from": "demand_standard"}, http.StatusCreated)
	uno, due, tre, quattro, nessuno := e.as("uno"), e.as("due"), e.as("tre"), e.as("quattro"), e.as("nessuno")
	ctx := context.Background()
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := testDB.Owner.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Per un oggetto, di persona: è un incarico del ruolo «Gestore di un processo» con l'oggetto indicato.
	one := e.assign("processes", "process", "demand_standard", map[string]any{"member_id": e.ids["uno"]})
	if n := count(`select count(*) from role_assignments ra join roles r on r.tenant_id = ra.tenant_id and r.id = ra.role_id
		where ra.id = $1 and r.key = 'config_object_processes' and ra.config_kind = 'process' and ra.config_key = 'demand_standard'
		  and ra.member_id = $2`, one, e.ids["uno"]); n != 1 {
		t.Fatalf("l'incarico d'oggetto non è un incarico: %d", n)
	}
	uno.do("PATCH", "/api/v1/processes/demand_standard", map[string]any{"description": "dal gestore"}, http.StatusOK)
	uno.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "no"}, http.StatusForbidden)
	adm.do("POST", "/api/v1/config-owners", map[string]any{"area": "processes", "kind": "process", "key": "demand_standard", "member_id": e.ids["uno"]}, http.StatusUnprocessableEntity)

	// Per gruppo.
	g := e.group("Gestori", "due")
	byGroup := e.assign("processes", "process", "altro_processo", map[string]any{"group_id": g})
	due.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "dal gruppo"}, http.StatusOK)

	// Per unità titolare: chi ne fa parte gestisce.
	unit := adm.do("POST", "/api/v1/org-units", map[string]any{"name": "Ufficio processi", "kind": "division"}, http.StatusCreated)
	if _, err := testDB.Owner.Exec(ctx, `insert into unit_members (tenant_id, unit_id, member_id)
		select tenant_id, id, $2 from org_units where id = $1`, unit["id"], e.ids["quattro"]); err != nil {
		t.Fatal(err)
	}
	byUnit := e.assign("processes", "process", "altro_processo", map[string]any{"holder_unit_id": unit["id"]})
	quattro.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "dall'unità"}, http.StatusOK)
	e.revoke(byUnit)
	quattro.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "no"}, http.StatusForbidden)

	// Scaduto: non vale più.
	if _, err := testDB.Owner.Exec(ctx, `update role_assignments set valid_from = now() - interval '2 days',
		expires_at = now() - interval '1 day' where id = $1`, one); err != nil {
		t.Fatal(err)
	}
	uno.do("PATCH", "/api/v1/processes/demand_standard", map[string]any{"description": "scaduto"}, http.StatusForbidden)
	if items := asList(adm.do("GET", "/api/v1/config-owners?area=processes&kind=process&key=demand_standard", nil, http.StatusOK)["items"]); len(items) != 0 {
		t.Fatalf("un incarico scaduto non è un responsabile: %v", items)
	}

	// Revocato: non vale più e resta nella storia.
	e.revoke(byGroup)
	due.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "no"}, http.StatusForbidden)
	if n := count(`select count(*) from role_assignments where id = $1 and revoked_at is not null`, byGroup); n != 1 {
		t.Fatalf("la revoca deve restare nella storia: %d", n)
	}

	// Per un'area intera: «Gestore organizzazione» (nessun permesso di modulo) e «Gestore requisiti» (con il permesso).
	nessuno.do("GET", "/api/v1/config-audit?area=calendars", nil, http.StatusForbidden)
	e.assign("organization", "", "", map[string]any{"member_id": e.ids["nessuno"]})
	nessuno.do("GET", "/api/v1/config-audit?area=calendars", nil, http.StatusOK)
	e.assign("requirements", "", "", map[string]any{"member_id": e.ids["tre"]})
	mine := asList(tre.do("GET", "/api/v1/me/config", nil, http.StatusOK)["areas"])
	if len(mine) != 1 || asObj(mine[0])["area"] != "requirements" || asObj(mine[0])["all"] != true {
		t.Fatalf("le mie aree: %v", mine)
	}
	if n := count(`select count(*) from roles where key = 'config_requirements' and 'requirements.admin' = any(permissions)`); n == 0 {
		t.Fatal("il ruolo d'area porta il permesso di modulo")
	}
	tre.do("GET", "/api/v1/requirement-config", nil, http.StatusOK)

	// Chi amministra passa sempre.
	adm.do("PATCH", "/api/v1/processes/altro_processo", map[string]any{"description": "amministratore"}, http.StatusOK)
	adm.do("GET", "/api/v1/config-audit?area=calendars", nil, http.StatusOK)
}
