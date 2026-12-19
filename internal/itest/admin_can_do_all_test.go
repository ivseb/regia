//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// L'amministratore dell'organizzazione può tutto (engine/by_admin.go), il caso di PRJ-3: un progetto con
// le valutazioni dei work package del team Sicurezza e del team Architetture aperte non si avvia.
//
//   - chi non è amministratore legge sul cancello quali valutazioni lo bloccano e chi deve agire;
//   - l'amministratore, che non è nel team, compila la valutazione d'ufficio, la manda in esame e ne
//     decide l'esito (con la motivazione): storia, audit e avviso al team lo dicono;
//   - per l'altra valutazione scavalca il cancello del progetto con la motivazione.
func TestAdminAssessmentsAndGate(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("admv-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Admin può tutto", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []struct{ name, display, group string }{{"sec", "Giulia Sala", "Sicurezza"}, {"arc", "Marco Gallo", "Architetture"}, {"lead", "Paolo Riva", ""}} {
		in := tenant.MemberInput{TenantSlug: slug, Email: m.name + "@" + slug + ".test", Name: m.display, Password: testPassword, Roles: []string{"editor"}}
		if m.group != "" {
			in.Roles, in.Groups, in.Units = []string{"assessor"}, []string{m.group}, reviewUnitOfGroup(m.group)
		}
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
		if _, err := api.ApplyModel(ctx, tx, adminID, api.LeanModelKey); err != nil {
			return err
		}
		// Il pacchetto di partenza fa dell'amministratore il responsabile di ogni team valutatore: qui
		// l'amministratore non ha nessun altro ruolo, i team decidono da soli.
		_, err := tx.Exec(ctx, `update org_units set manager_id = null where id in (select unit_id from review_types)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)
	sec := login(t, srv.URL, "sec@"+slug+".test", testPassword)
	lead := login(t, srv.URL, "lead@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// Progetto con un work package sul CRM (criticità alta): security e design review obbligatorie.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": lead.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team,criticita\nCRM,CRM clienti,Web,alta\n"}, http.StatusOK)
	var appID, webTeam string
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		appID = obj(a)["id"].(string)
	}
	for _, tm := range list(admin.do("GET", "/api/v1/teams", nil, http.StatusOK)["items"]) {
		if obj(tm)["name"] == "Web" {
			webTeam = obj(tm)["id"].(string)
		}
	}
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Nuovo CRM", "template": "mixed"}, http.StatusCreated)
	pk, prjID := prj["key"].(string), prj["id"].(string)
	wp := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "CRM", "delivery_mode": "agile",
		"team_id": webTeam, "application_id": appID, "estimate_effort_days": 5}, http.StatusCreated)
	admin.do("POST", "/api/v1/elements/"+wp["id"].(string)+"/transitions", map[string]any{"to": "Proposto"}, http.StatusOK)
	keys := map[string]string{}
	for _, it := range list(admin.do("GET", "/api/v1/elements/"+wp["key"].(string)+"/reviews", nil, http.StatusOK)["items"]) {
		keys[obj(it)["type_key"].(string)] = obj(it)["key"].(string)
	}
	secKey, desKey := keys["security_review_wp"], keys["design_review_wp"]
	if secKey == "" || desKey == "" {
		t.Fatalf("valutazioni del work package: %v", keys)
	}

	// --- 1. Il cancello del progetto elenca le valutazioni che lo bloccano e chi deve agire -------------
	gateOf := func(u *user) (map[string]any, bool) {
		det := u.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK)
		for _, tv := range append(list(det["transitions"]), list(det["reserved_transitions"])...) {
			if obj(tv)["to"] == "In esecuzione" {
				for _, g := range list(obj(tv)["gates"]) {
					if obj(g)["key"] == "assessments" {
						return obj(g), obj(tv)["can_override"] == true
					}
				}
			}
		}
		return nil, false
	}
	g, leadOverride := gateOf(lead)
	if g == nil || g["passed"] == true || leadOverride {
		t.Fatalf("cancello per chi non amministra: %v (scavalcabile %v)", g, leadOverride)
	}
	whoOf := map[string]string{}
	for _, it := range list(g["items"]) {
		whoOf[obj(it)["key"].(string)] = obj(it)["who"].(string)
	}
	if !strings.Contains(whoOf[secKey], "Sicurezza") && !strings.Contains(whoOf[secKey], "Paolo Riva") || whoOf[desKey] == "" {
		t.Fatalf("chi deve agire sul cancello: %v", whoOf)
	}
	if _, adminOverride := gateOf(admin); !adminOverride {
		t.Fatal("l'amministratore non può scavalcare il cancello")
	}

	// --- 2. La valutazione della Sicurezza: l'amministratore la compila e la decide d'ufficio ----------
	v := admin.do("GET", "/api/v1/reviews/"+secKey, nil, http.StatusOK)
	can := obj(v["can"])
	if can["by_admin"] != true || can["answer_all"] != true || can["assign"] != true || !strings.Contains(can["team_who"].(string), "Giulia Sala") {
		t.Fatalf("poteri d'ufficio sulla scheda: %v", can)
	}
	// Chi non è nel team né amministra legge chi agisce.
	if c := obj(lead.do("GET", "/api/v1/reviews/"+secKey, nil, http.StatusOK)["can"]); c["by_admin"] == true || c["who"] == "" {
		t.Fatalf("spiegazione per chi non agisce: %v", c)
	}
	var firstQ string
	for _, s := range list(obj(v["template"])["sections"]) {
		for _, q := range list(obj(s)["questions"]) {
			if firstQ == "" && obj(q)["type"] == "text" {
				firstQ = obj(q)["key"].(string)
			}
		}
	}
	if firstQ == "" {
		t.Fatal("nessuna domanda di testo nel modello")
	}
	admin.do("PUT", "/api/v1/reviews/"+secKey+"/answers", map[string]any{"answers": map[string]any{firstQ: "compilata d'ufficio"}}, http.StatusOK)
	admin.do("PUT", "/api/v1/reviews/"+secKey+"/answers", map[string]any{"answers": map[string]any{firstQ: "compilata d'ufficio, di nuovo"}}, http.StatusOK)
	reviewID := obj(v["element"])["id"].(string)
	move := func(u *user, id, to, comment string, override bool, status int) map[string]any {
		t.Helper()
		return u.do("POST", "/api/v1/elements/"+id+"/transitions", map[string]any{"to": to, "comment": comment, "override": override}, status)
	}
	// «Invia al team» spetta a chi avvia il questionario e il questionario non è completo: l'amministratore
	// forza il ruolo e scavalca il cancello, ma solo con la motivazione.
	move(admin, reviewID, "Inviata al team", "", false, http.StatusUnprocessableEntity)
	move(admin, reviewID, "Inviata al team", "", true, http.StatusUnprocessableEntity)
	move(admin, reviewID, "Inviata al team", "collaudo: la compilo io", true, http.StatusOK)
	move(admin, reviewID, "In esame", "il team è assente", false, http.StatusOK)
	// Le prescrizioni proposte dalle regole si scartano; l'esito d'ufficio chiede la motivazione.
	v = admin.do("GET", "/api/v1/reviews/"+secKey, nil, http.StatusOK)
	if c := obj(v["can"]); c["decide"] != true || c["prescribe"] != true {
		t.Fatalf("esito d'ufficio non offerto: %v", c)
	}
	for _, p := range list(v["prescriptions"]) {
		if obj(p)["status"] == "proposed" {
			admin.do("PATCH", "/api/v1/reviews/"+secKey+"/prescriptions/"+obj(p)["id"].(string), map[string]any{"status": "rejected"}, http.StatusOK)
		}
	}
	var positive string
	for _, o := range list(v["outcomes"]) {
		if obj(o)["polarity"] == "positive" {
			positive = obj(o)["key"].(string)
		}
	}
	res := admin.doRaw("POST", "/api/v1/reviews/"+secKey+"/decision", map[string]any{"outcome": positive})
	if res.status != http.StatusUnprocessableEntity || !strings.Contains(res.body, "validation.by_admin_reason") {
		t.Fatalf("esito d'ufficio senza motivazione: %d %s", res.status, res.body)
	}
	admin.do("POST", "/api/v1/reviews/"+secKey+"/decision", map[string]any{"outcome": positive, "reason": "collaudo del 4/12"}, http.StatusOK)

	// Storia, audit e avviso al team.
	var byAdmin, audits, notices, leadNotices int
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		if err := tx.QueryRow(ctx, `select count(*) from activities where element_id = $1 and kind = 'by_admin'
			and field_key in ('review.answer', 'review.decide')`, reviewID).Scan(&byAdmin); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `select count(*) from notifications where kind = 'by_admin' and member_id = $1`, lead.member).Scan(&leadNotices); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `select count(*) from notifications where kind = 'by_admin' and member_id = $1`, sec.member).Scan(&notices)
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log a join tenants t on t.id = a.tenant_id
		where t.slug = $1 and a.action = 'admin.by_admin' and a.payload->>'by_admin' = 'true'`, slug).Scan(&audits); err != nil {
		t.Fatal(err)
	}
	// Compilazione (una volta sola, non a ogni salvataggio) ed esito; la compilazione la sa chi avvia il
	// questionario (il referente del team Web), l'esito il team Sicurezza.
	if byAdmin != 2 || audits < 2 || notices != 1 || leadNotices != 1 {
		t.Fatalf("d'ufficio: storia %d, audit %d, avvisi al team %d, al referente %d", byAdmin, audits, notices, leadNotices)
	}

	// --- 3. La design review resta aperta: l'amministratore scavalca il cancello del progetto ----------
	move(lead, prjID, "In esecuzione", "", true, http.StatusUnprocessableEntity)
	move(admin, prjID, "In esecuzione", "", false, http.StatusUnprocessableEntity)
	res = admin.doRaw("POST", "/api/v1/elements/"+prjID+"/transitions", map[string]any{"to": "In esecuzione", "override": true})
	if res.status != http.StatusUnprocessableEntity || !strings.Contains(res.body, "validation.by_admin_reason") {
		t.Fatalf("scavalcare senza motivazione: %d %s", res.status, res.body)
	}
	move(admin, prjID, "In esecuzione", "avvio deciso dal comitato, la design review segue", true, http.StatusOK)
	hist := list(admin.do("GET", "/api/v1/elements/"+prjID+"/activity", nil, http.StatusOK)["items"])
	found := slices.ContainsFunc(hist, func(a any) bool {
		ad := obj(obj(a)["added"])
		return obj(a)["kind"] == "state" && ad["by_admin"] == true && len(list(ad["gates_overridden"])) > 0
	})
	if !found {
		t.Fatalf("storia del progetto senza lo scavalcamento: %v", hist)
	}

	// Il cancello di una fase del piano: il work package della fase dopo si avvia d'ufficio, e il controllo
	// dei progetti dopo il passaggio non lo respinge di nuovo.
	phases := list(admin.do("GET", "/api/v1/projects/"+pk+"/plan", nil, http.StatusOK)["phases"])
	admin.do("PATCH", "/api/v1/plan-phases/"+obj(phases[0])["id"].(string), map[string]any{"gate_enabled": true}, http.StatusOK)
	wp2 := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Portale",
		"delivery_mode": "waterfall", "phase_id": obj(phases[1])["id"].(string)}, http.StatusCreated)
	var start map[string]any
	for _, tv := range list(admin.do("GET", "/api/v1/elements/"+wp2["key"].(string), nil, http.StatusOK)["transitions"]) {
		if obj(tv)["can_override"] == true && obj(tv)["to"] == "In corso" {
			start = obj(tv)
		}
	}
	if start == nil {
		t.Fatal("il work package dietro il cancello di fase non si avvia d'ufficio")
	}
	move(admin, wp2["id"].(string), "In corso", "partenza decisa dal comitato", true, http.StatusOK)

	// --- 4. Nessuna API respinge l'amministratore per un permesso ----------------------------------
	// Ogni rotta dell'API, con gli identificativi veri di questo scenario (progetto, work package,
	// valutazioni, applicazione, team, una persona): un rifiuto di permesso all'amministratore è un
	// controllo che non passa da engine.ActsAsAdmin. Le cancellazioni restano fuori (spostano lo scenario),
	// e così sessione, profilo personale e portale dei fornitori. I rifiuti che non sono permessi
	// dell'organizzazione (superamministratore dell'istanza, portale dei fornitori, token API) sono attesi.
	expected := map[string]bool{"platform.admin_required": true, "perimeter.not_supplier": true, "auth.session_required": true,
		"oauth.disabled": true, "oauth.csrf": true, "request.cross_origin": true}
	skip := func(method, path string) bool {
		return method == http.MethodDelete || strings.HasPrefix(path, "/api/v1/auth/") || strings.HasPrefix(path, "/api/v1/me") ||
			strings.HasPrefix(path, "/api/v1/supplier-portal") || strings.HasPrefix(path, "/api/v1/platform") ||
			strings.HasPrefix(path, "/api/v1/oauth") || strings.Contains(path, "/tenant/mfa") || path == "/api/v1/events" || strings.HasPrefix(path, "/api/v1/sandbox")
	}
	ids := []string{prjID, pk, wp["id"].(string), secKey, desKey, appID, webTeam, sec.member}
	param := regexp.MustCompile(`\{[^}]+\}`)
	var denied []string
	checked := 0
	for _, rt := range apiRoutes(t) {
		if skip(rt.method, rt.path) {
			continue
		}
		cands := ids
		if !param.MatchString(rt.path) {
			cands = ids[:1]
		}
		for _, id := range cands {
			status, code := sweepCall(t, admin, rt.method, param.ReplaceAllString(rt.path, id))
			checked++
			if status == http.StatusUnauthorized {
				t.Fatalf("l'amministratore ha perso la sessione dopo %s %s", rt.method, rt.path)
			}
			if status == http.StatusForbidden && !expected[code] {
				denied = append(denied, rt.method+" "+rt.path+" ("+id+") → "+code)
				break
			}
		}
	}
	if len(denied) > 0 {
		t.Fatalf("%d API respingono l'amministratore:\n  %s", len(denied), strings.Join(denied, "\n  "))
	}
	t.Logf("amministratore: %d chiamate senza rifiuti di permesso", checked)
}

// sweepCall è rawCall con un limite di tempo: le risposte in streaming (assistente) non fermano la scansione.
func sweepCall(t *testing.T, u *user, method, path string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var body io.Reader
	if method != http.MethodGet {
		body = strings.NewReader("{}")
	}
	req, err := http.NewRequestWithContext(ctx, method, u.base+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := u.c.Do(req)
	if err != nil {
		return 0, "timeout"
	}
	defer resp.Body.Close()
	var pr struct {
		Code string `json:"code"`
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = json.Unmarshal(raw, &pr)
	return resp.StatusCode, pr.Code
}
