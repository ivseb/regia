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
	"regia/internal/modules/grc"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/requirements"
	"regia/internal/modules/reviews"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Verifica di usabilità, quarta ondata (4B): perimetri non applicabili di un controllo (G31),
// passaggio di consegne prima della sospensione (G36), requisito modificabile (G26), spazi
// documentali archiviabili (F16), revisione e archiviazione dei modelli (F17), rischio segnalato
// da chi non è risk manager (F18), eliminazione degli elementi senza storia e archiviazione dei
// team (F20), aree delegabili di conformità, rischi, continuità e documenti (F23).
func TestUsabilita4B(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("u4b-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, reviews.Provision, requirements.Provision, grc.Provision,
		risk.Provision, knowledge.Provision, work.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Quarta ondata", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov}); err != nil {
		t.Fatal(err)
	}
	people := map[string]tenant.MemberInput{
		"co":      {Roles: []string{"compliance_officer"}, Groups: []string{"Compliance"}},
		"ed":      {Roles: []string{"editor"}},
		"view":    {Roles: []string{"viewer"}},
		"uscente": {Roles: []string{"editor"}},
		"erede":   {Roles: []string{"editor"}},
		"dm":      {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
	}
	for name, in := range people {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", strings.ToUpper(name[:1])+name[1:], testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	rq := requirements.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Work: work.Register(eng), Risk: risk.Register(eng, ap), Reviews: reviews.Register(eng), Requirements: rq, GRC: grc.Register(eng),
		Knowledge: knowledge.Register(eng, ap),
		Log:       slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web:       os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	t.Cleanup(func() { srv.Close(); apiSrv.Close() })
	u := map[string]*user{"admin": login(t, srv.URL, "admin@"+slug+".test", testPassword)}
	for name := range people {
		u[name] = login(t, srv.URL, name+"@"+slug+".test", testPassword)
	}
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	admin, co := u["admin"], u["co"]

	// --- G31: «Non si applica qui» su un perimetro, con i quattro occhi.
	co.do("POST", "/api/v1/grc/starters/dora", map[string]any{"enable": true}, http.StatusCreated)
	ctl := co.do("POST", "/api/v1/grc/controls", map[string]any{"title": "Backup cifrati", "text": "I backup sono cifrati.",
		"requirements": []any{map[string]any{"ref": "dora:Art. 9"}}}, http.StatusCreated)
	ctlKey := ctl["key"].(string)
	co.do("PATCH", "/api/v1/grc/controls/"+ctlKey, map[string]any{"owner_id": co.member}, http.StatusOK)
	co.do("POST", "/api/v1/elements/"+ctl["id"].(string)+"/transitions", map[string]any{"to": "In esercizio"}, http.StatusOK)
	scopes := "/api/v1/grc/controls/" + ctlKey + "/scopes"
	c := co.do("GET", "/api/v1/grc/controls/"+ctlKey, nil, http.StatusOK)
	needs := list(c["needs"])
	if len(needs) == 0 {
		t.Fatalf("il controllo deve servire in almeno un perimetro: %v", c)
	}
	sc := obj(obj(needs[0])["scope"])
	item := map[string]any{"scope": sc["kind"], "target": sc["id"], "status": "not_applicable"}
	// Senza motivazione no; l'editor non decide.
	co.do("PUT", scopes, map[string]any{"items": []any{item}}, http.StatusUnprocessableEntity)
	item["justification"] = "I backup di questo perimetro sono del fornitore, cifrati da contratto"
	u["ed"].do("PUT", scopes, map[string]any{"items": []any{item}}, http.StatusForbidden)
	// Il compliance officer propone: serve il sì di un secondo responsabile.
	if r := co.do("PUT", scopes, map[string]any{"items": []any{item}}, http.StatusAccepted); r["proposed"] != true {
		t.Fatalf("proposta attesa: %v", r)
	}
	if c := co.do("GET", "/api/v1/grc/controls/"+ctlKey, nil, http.StatusOK); len(list(c["needs"])) != len(needs) {
		t.Fatalf("prima del sì il perimetro resta: %v", c["needs"])
	}
	var propID string
	for _, p := range list(admin.do("GET", "/api/v1/config-proposals?status=pending&kind=control_applicability", nil, http.StatusOK)["items"]) {
		if obj(p)["key"] == ctlKey {
			propID = obj(p)["id"].(string)
		}
	}
	if propID == "" {
		t.Fatal("proposta sui perimetri non trovata")
	}
	admin.do("POST", "/api/v1/config-proposals/"+propID+"/approve", nil, http.StatusOK)
	c = co.do("GET", "/api/v1/grc/controls/"+ctlKey, nil, http.StatusOK)
	excluded := false
	for _, s := range list(c["scopes"]) {
		if obj(s)["status"] == "not_applicable" && obj(obj(s)["scope"])["kind"] == sc["kind"] && obj(s)["justification"] != "" {
			excluded = true
		}
	}
	for _, n := range list(c["needs"]) {
		if obj(obj(n)["scope"])["kind"] == sc["kind"] && obj(obj(n)["scope"])["id"] == sc["id"] {
			t.Fatalf("il perimetro escluso non deve più servire: %v", c["needs"])
		}
	}
	if !excluded {
		t.Fatalf("decisione non registrata: %v", c["scopes"])
	}
	// Si applica di nuovo: l'amministratore manda l'elenco senza la decisione.
	admin.do("PUT", scopes, map[string]any{"items": []any{}}, http.StatusOK)
	if c := co.do("GET", "/api/v1/grc/controls/"+ctlKey, nil, http.StatusOK); len(list(c["needs"])) != len(needs) {
		t.Fatalf("il perimetro deve tornare: %v", c["needs"])
	}

	// --- G26: categoria, metodo di verifica e chi verifica si cambiano.
	cfg := admin.do("GET", "/api/v1/requirement-config", nil, http.StatusOK)
	var teams []string
	for _, tm := range list(cfg["teams"]) {
		teams = append(teams, obj(tm)["key"].(string))
	}
	if len(teams) < 2 {
		t.Fatalf("servono due team verificatori: %v", cfg["teams"])
	}
	br := u["ed"].do("POST", "/api/v1/demand/requests", map[string]any{"title": "Portale fornitori"}, http.StatusCreated)
	brKey := br["key"].(string)
	rv := u["dm"].do("POST", "/api/v1/elements/"+brKey+"/requirements", map[string]any{"title": "Accesso con MFA", "category": "Sicurezza",
		"scope": "project", "verifier_team": teams[0]}, http.StatusCreated)
	reqKey := obj(rv["requirement"])["key"].(string)
	if rv["can"].(map[string]any)["edit"] != true {
		t.Fatalf("chi crea il requisito deve poterlo modificare: %v", rv["can"])
	}
	u["view"].do("PATCH", "/api/v1/requirements/"+reqKey, map[string]any{"category": "Altro"}, http.StatusForbidden)
	rv = u["dm"].do("PATCH", "/api/v1/requirements/"+reqKey, map[string]any{"category": "Identità", "verification_method": "manual",
		"verification_criterion": "Prova di accesso con secondo fattore", "verifier_team": teams[1], "verifier_role": ""}, http.StatusOK)
	ri := obj(rv["requirement"])
	if ri["category"] != "Identità" || ri["verifier_team_key"] != teams[1] || ri["verification_criterion"] != "Prova di accesso con secondo fattore" {
		t.Fatalf("modifica del requisito: %v", ri)
	}

	// --- F23: aree delegabili nuove. Il responsabile della conformità ha grc.admin, quello dei
	// documenti i modelli di tutti gli spazi; un'area sconosciuta si rifiuta.
	admin.do("POST", "/api/v1/config-owners", map[string]any{"area": "inventata", "member_id": u["view"].member}, http.StatusUnprocessableEntity)
	for _, area := range []string{"compliance", "risks", "continuity", "documents"} {
		admin.do("POST", "/api/v1/config-owners", map[string]any{"area": area, "member_id": u["view"].member}, http.StatusCreated)
	}
	view := login(t, srv.URL, "view@"+slug+".test", testPassword)
	perms := list(obj(view.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"])["permissions"])
	for _, p := range []string{"grc.admin", "risk.admin", "continuity.admin"} {
		if !slices.Contains(perms, any(p)) {
			t.Fatalf("il responsabile dell'area deve avere %s: %v", p, perms)
		}
	}

	// --- F16 e F17: spazio archiviato e modelli con revisione e archiviazione.
	sp := u["ed"].do("POST", "/api/v1/kb/spaces", map[string]any{"key": "PROC", "name": "Procedure"}, http.StatusCreated)
	if sp["archived"] != false {
		t.Fatalf("spazio nuovo: %v", sp)
	}
	u["view"].do("PATCH", "/api/v1/kb/spaces/PROC", map[string]any{"archived": true}, http.StatusForbidden)
	u["ed"].do("PATCH", "/api/v1/kb/spaces/PROC", map[string]any{"archived": true}, http.StatusOK)
	inList := func(who *user, path, key string) bool {
		for _, s := range list(who.do("GET", path, nil, http.StatusOK)["items"]) {
			if obj(s)["key"] == key {
				return true
			}
		}
		return false
	}
	if inList(u["ed"], "/api/v1/kb/spaces", "PROC") || !inList(u["ed"], "/api/v1/kb/archived-spaces", "PROC") {
		t.Fatal("lo spazio archiviato esce dall'elenco e compare tra gli archiviati")
	}
	if tr := u["ed"].do("GET", "/api/v1/kb/spaces/PROC", nil, http.StatusOK); obj(tr["space"])["archived"] != true {
		t.Fatalf("lo spazio archiviato resta leggibile: %v", tr["space"])
	}
	u["ed"].do("PATCH", "/api/v1/kb/spaces/PROC", map[string]any{"archived": false}, http.StatusOK)
	if !inList(u["ed"], "/api/v1/kb/spaces", "PROC") {
		t.Fatal("lo spazio ripristinato torna nell'elenco")
	}
	tp := u["ed"].do("POST", "/api/v1/kb/spaces/PROC/templates", map[string]any{"key": "istruzione", "name": "Istruzione", "review_months": 0}, http.StatusCreated)
	if tp["review_months"] != nil {
		t.Fatalf("0 mesi = nessuna revisione: %v", tp)
	}
	tpID := tp["id"].(string)
	tp = u["ed"].do("PATCH", "/api/v1/kb/templates/"+tpID, map[string]any{"review_months": 6, "archived": true}, http.StatusOK)
	if tp["review_months"] != float64(6) || tp["archived"] != true {
		t.Fatalf("revisione e archiviazione del modello: %v", tp)
	}
	tp = u["ed"].do("PATCH", "/api/v1/kb/templates/"+tpID, map[string]any{"review_months": 0}, http.StatusOK)
	if tp["review_months"] != nil {
		t.Fatalf("la revisione si toglie: %v", tp)
	}
	u["ed"].do("PATCH", "/api/v1/kb/templates/"+tpID, map[string]any{"review_months": 61}, http.StatusUnprocessableEntity)
	// I modelli di tutti gli spazi: il responsabile dell'area «Documenti» li modifica, l'editor no.
	var global string
	for _, x := range list(view.do("GET", "/api/v1/kb/spaces/PROC/templates", nil, http.StatusOK)["items"]) {
		if obj(x)["space_key"] == nil || obj(x)["space_key"] == "" {
			global = obj(x)["id"].(string)
			if obj(x)["can_edit"] != true {
				t.Fatalf("il responsabile dei documenti modifica i modelli comuni: %v", x)
			}
		}
	}
	if global == "" {
		t.Fatal("manca un modello comune")
	}
	u["ed"].do("PATCH", "/api/v1/kb/templates/"+global, map[string]any{"review_months": 24}, http.StatusForbidden)
	view.do("PATCH", "/api/v1/kb/templates/"+global, map[string]any{"review_months": 24}, http.StatusOK)

	// --- F18: chi crea elementi segnala un rischio; titolare, residuo e trattamento no.
	u["view"].do("POST", "/api/v1/risks", map[string]any{"title": "x"}, http.StatusCreated) // ora è responsabile dei rischi (F23)
	u["dm"].do("POST", "/api/v1/risks", map[string]any{"title": "Fornitore unico", "owner_id": u["dm"].member}, http.StatusUnprocessableEntity)
	u["dm"].do("POST", "/api/v1/risks", map[string]any{"title": "Fornitore unico", "treatment": "accept"}, http.StatusUnprocessableEntity)
	rk := u["dm"].do("POST", "/api/v1/risks", map[string]any{"title": "Fornitore unico del pagamento", "description": "Se il fornitore si ferma, si fermano i pagamenti.",
		"category": "Terze parti", "inherent_likelihood": 2, "inherent_impact": 3}, http.StatusCreated)
	if rk["key"] == nil || obj(rk)["owner_id"] != nil {
		t.Fatalf("rischio segnalato: %v", rk)
	}

	// --- F20: elementi senza storia si eliminano; con storia no. I team si archiviano.
	app1 := admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Doppione import", "code": "DUP"}, http.StatusCreated)
	app2 := admin.do("POST", "/api/v1/architecture/applications", map[string]any{"name": "Con storia", "code": "HIS"}, http.StatusCreated)
	k1, k2 := app1["key"].(string), app2["key"].(string)
	admin.do("POST", "/api/v1/elements/"+app2["id"].(string)+"/comments", map[string]any{"body": "Da tenere"}, http.StatusCreated)
	if ch := u["view"].do("GET", "/api/v1/elements/"+k1+"/deletion", nil, http.StatusOK); ch["allowed"] != false {
		t.Fatalf("chi non gestisce il catalogo non elimina: %v", ch)
	}
	if ch := admin.do("GET", "/api/v1/elements/"+k2+"/deletion", nil, http.StatusOK); ch["can_delete"] != false || len(list(ch["blockers"])) != 1 ||
		obj(list(ch["blockers"])[0])["code"] != "comments" {
		t.Fatalf("un elemento con commenti non si elimina: %v", ch)
	}
	admin.do("DELETE", "/api/v1/elements/"+k2, nil, http.StatusUnprocessableEntity)
	u["view"].do("DELETE", "/api/v1/elements/"+k1, nil, http.StatusForbidden)
	admin.do("DELETE", "/api/v1/elements/"+brKey, nil, http.StatusUnprocessableEntity) // una richiesta non si elimina da qui
	if ch := admin.do("GET", "/api/v1/elements/"+k1+"/deletion", nil, http.StatusOK); ch["can_delete"] != true {
		t.Fatalf("il doppione si elimina: %v", ch)
	}
	admin.do("DELETE", "/api/v1/elements/"+k1, nil, http.StatusNoContent)
	admin.do("GET", "/api/v1/elements/"+k1, nil, http.StatusNotFound)
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		if obj(a)["code"] == "DUP" {
			t.Fatal("l'applicazione eliminata non compare nel catalogo")
		}
	}
	// --- Accordatura A: l'eliminazione si offre solo nella fase iniziale; un elemento chiuso non si modifica da qui.
	rkKey := rk["key"].(string)
	if ch := admin.do("GET", "/api/v1/elements/"+rkKey+"/deletion", nil, http.StatusOK); ch["can_delete"] != true {
		t.Fatalf("un rischio appena segnalato si elimina: %v", ch)
	}
	rkID := obj(admin.do("GET", "/api/v1/elements/"+rkKey, nil, http.StatusOK)["element"])["id"].(string)
	admin.do("POST", "/api/v1/elements/"+rkID+"/transitions", map[string]any{"to": "Chiuso", "comment": "L'applicazione è dismessa"}, http.StatusOK)
	if ch := admin.do("GET", "/api/v1/elements/"+rkKey+"/deletion", nil, http.StatusOK); ch["can_delete"] != false ||
		obj(list(ch["blockers"])[0])["code"] != "phase" {
		t.Fatalf("un rischio fuori dalla fase iniziale non si elimina: %v", ch)
	}
	closed := admin.do("GET", "/api/v1/elements/"+rkKey, nil, http.StatusOK)
	cv := obj(closed["element"])
	// Chiuso: si modifica solo d'ufficio, da amministratore (engine/ufficio.go), e la storia lo dice.
	admin.do("PATCH", "/api/v1/elements/"+cv["id"].(string), map[string]any{"version": cv["version"], "title": "Da riaprire"}, http.StatusOK)
	if !slices.ContainsFunc(list(admin.do("GET", "/api/v1/elements/"+rkKey+"/activity", nil, http.StatusOK)["items"]), func(a any) bool {
		return obj(a)["kind"] == "by_admin" && obj(a)["field_key"] == "element.edit_locked"
	}) {
		t.Fatal("modifica d'ufficio di un elemento chiuso senza traccia nella storia")
	}
	tm := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Team doppio"}, http.StatusCreated)
	tmID := tm["id"].(string)
	u["dm"].do("POST", "/api/v1/teams/"+tmID+"/archive", map[string]any{"archived": true}, http.StatusForbidden)
	admin.do("POST", "/api/v1/teams/"+tmID+"/archive", map[string]any{"archived": true}, http.StatusNoContent)
	for _, x := range list(admin.do("GET", "/api/v1/teams", nil, http.StatusOK)["items"]) {
		if obj(x)["id"] == tmID {
			t.Fatal("il team archiviato esce dall'elenco")
		}
	}
	found := false
	for _, x := range list(admin.do("GET", "/api/v1/teams/archived", nil, http.StatusOK)["items"]) {
		found = found || obj(x)["id"] == tmID
	}
	if !found {
		t.Fatal("il team archiviato compare tra gli archiviati")
	}
	admin.do("POST", "/api/v1/teams/"+tmID+"/archive", map[string]any{"archived": false}, http.StatusNoContent)

	// --- G36: cosa resta senza responsabile e passaggio di consegne.
	usc, erede := u["uscente"], u["erede"]
	br2 := u["ed"].do("POST", "/api/v1/demand/requests", map[string]any{"title": "App mobile", "sponsor_id": usc.member}, http.StatusCreated)
	br2Key := br2["key"].(string)
	co.do("PATCH", "/api/v1/grc/controls/"+ctlKey, map[string]any{"owner_id": usc.member}, http.StatusOK)
	tl := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Mobile", "lead_id": usc.member}, http.StatusCreated)
	usc.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOCMOB", "name": "Documenti mobile"}, http.StatusCreated)
	admin.do("POST", "/api/v1/config-owners", map[string]any{"area": "documents", "member_id": usc.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/config-owners", map[string]any{"area": "documents", "member_id": erede.member}, http.StatusCreated)
	today := time.Now().Format("2006-01-02")
	u["dm"].do("POST", "/api/v1/me/delegations", map[string]any{"to_member_id": usc.member, "from": today, "to": time.Now().AddDate(0, 0, 10).Format("2006-01-02")}, http.StatusCreated)

	path := "/api/v1/admin/members/" + usc.member + "/handover"
	u["ed"].do("GET", path, nil, http.StatusForbidden)
	h := admin.do("GET", path, nil, http.StatusOK)
	kinds := map[string]int{}
	var sponsor map[string]any
	for _, it := range list(h["items"]) {
		kinds[obj(it)["kind"].(string)]++
		if obj(it)["kind"] == "role" && obj(it)["role"] == "sponsor" {
			sponsor = obj(it)
		}
	}
	for _, k := range []string{"role", "control", "team", "space", "config", "delegation"} {
		if kinds[k] == 0 {
			t.Fatalf("manca %s nelle consegne: %v", k, h["items"])
		}
	}
	if sponsor == nil || sponsor["key"] != br2Key || sponsor["single"] != true {
		t.Fatalf("lo sponsor della richiesta: %v", h["items"])
	}
	admin.do("POST", path, map[string]any{"to": usc.member}, http.StatusUnprocessableEntity)
	admin.do("POST", path, map[string]any{"to": erede.member, "kinds": []any{"role"}}, http.StatusUnprocessableEntity)
	res := admin.do("POST", path, map[string]any{"to": erede.member}, http.StatusOK)
	moved := obj(res["moved"])
	if moved["control"] != float64(1) || moved["team"] == nil || moved["space"] == nil || moved["config"] != float64(1) || moved["delegation"] != float64(1) {
		t.Fatalf("consegne passate: %v", res)
	}
	// Il ruolo con l'editor dei ruoli; poi non resta niente.
	admin.do("PUT", "/api/v1/elements/"+br2Key+"/stakeholders/sponsor", map[string]any{"reason": "prova", "member_id": erede.member, "replace": true}, http.StatusOK)
	if h := admin.do("GET", path, nil, http.StatusOK); len(list(h["items"])) != 0 {
		t.Fatalf("dopo il passaggio non resta niente: %v", h["items"])
	}
	if c := co.do("GET", "/api/v1/grc/controls/"+ctlKey, nil, http.StatusOK); c["owner_id"] != erede.member {
		t.Fatalf("il controllo passa all'erede: %v", c["owner_id"])
	}
	var lead any
	for _, x := range list(admin.do("GET", "/api/v1/teams", nil, http.StatusOK)["items"]) {
		if obj(x)["id"] == tl["id"] {
			lead = obj(x)["lead_id"]
		}
	}
	if lead != erede.member {
		t.Fatalf("il team passa all'erede: %v", lead)
	}
	admin.do("POST", "/api/v1/admin/members/"+usc.member+"/suspend", nil, http.StatusNoContent)
}
