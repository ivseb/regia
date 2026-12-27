//go:build devtools

package itest

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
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
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Le strade da cui chi non vede un elemento riservato (o una pagina di uno spazio riservato) ne leggeva lo stesso
// il nome: Finanza, vista di crisi ed evidenze, aggiornamenti in tempo reale, ore sull'elemento, ratifica fuori
// seduta. E chi può togliere la riservatezza. Le altre strade stanno in engine_confidentiality_test.go.

// centsOf raccoglie tutti gli importi (campi *_cents) di una risposta, in ordine: servono a dire che nascondere il
// nome di una voce non cambia i conti.
func centsOf(v any) []string {
	var out []string
	var walk func(k string, v any)
	walk = func(k string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for kk, vv := range x {
				walk(kk, vv)
			}
		case []any:
			for _, vv := range x {
				walk(k, vv)
			}
		case float64:
			if strings.HasSuffix(k, "_cents") {
				out = append(out, fmt.Sprintf("%s=%.0f", k, x))
			}
		}
	}
	walk("", v)
	slices.Sort(out)
	return out
}

// Punto 1. In Finanza la voce riservata resta, con i suoi importi, ma senza chiave, titolo e testi.
func TestConfidentialityFinance(t *testing.T) {
	e := newBudgetEnv(t, "rfin")
	period, ids := e.baseTree()
	cats := e.categories()
	segKey, segID := e.request("Fusione cobalto")
	sciKey, sciID := e.request("Cessione cobalto") // il suo budget non attinge da nessun nodo
	apKey, _ := e.request("Portale clienti")
	node := e.alloc(e.fin, period, ids["dev"], map[string]any{"element_id": segID, "amount_cents": 3_000_000, "note": "Serve per cobalto"}, http.StatusCreated)["id"].(string)
	budget := func(key string, extra map[string]any) string {
		body := map[string]any{"element": key, "fiscal_year_id": e.fy, "note": "Budget di cobalto",
			"lines": []map[string]any{{"cost_category_id": cats["CONS"], "amount_cents": 1_200_000}}}
		for k, v := range extra {
			body[k] = v
		}
		id := e.fin.do("POST", "/api/v1/finance/budgets", body, http.StatusCreated)["id"].(string)
		e.fin.do("POST", "/api/v1/finance/budgets/"+id+"/submit", nil, http.StatusOK)
		e.decideInbox(e.sponsor, "Budget 2026 · v1", "approved")
		return id
	}
	segB, apB := budget(segKey, map[string]any{"allocation_id": node}), budget(apKey, map[string]any{"note": ""})
	budget(sciKey, nil)
	line := func(b string) string {
		return e.fin.do("GET", "/api/v1/finance/budgets/"+b, nil, http.StatusOK)["lines"].([]any)[0].(map[string]any)["id"].(string)
	}
	e.fin.do("POST", "/api/v1/finance/transfers", map[string]any{"from_line_id": line(segB), "to_line_id": line(apB), "amount_cents": 100_000, "reason": "Da cobalto"}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/finance/costs", map[string]any{"element": segKey, "cost_category_id": cats["CONS"], "entry_date": "2026-03-01",
		"amount_cents": 250_000, "currency": "EUR", "source": "invoice", "description": "Consulenza cobalto"}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/finance/work-logs", map[string]any{"element": segKey, "member_id": e.team.member, "work_date": "2026-03-10", "hours": 8, "text": "Riunione cobalto"}, http.StatusCreated)
	e.fin.do("POST", "/api/v1/budget/transfers", map[string]any{"from_allocation_id": node, "to_allocation_id": ids["inf"], "amount_cents": 200_000, "reason": "Meno a cobalto"}, http.StatusCreated)

	paths := []string{"/api/v1/finance/overview", "/api/v1/finance/budgets?all=true", "/api/v1/finance/transfers", "/api/v1/finance/costs", "/api/v1/finance/work-logs",
		"/api/v1/budget/tree?period_id=" + period, "/api/v1/budget/allocations/" + node, "/api/v1/budget/allocations/" + node + "/movements",
		"/api/v1/budget/allocations/" + ids["inf"] + "/movements", "/api/v1/budget/transfers", "/api/v1/budget/periods/" + period + "/close-preview"}
	names := regexp.MustCompile(`(?i)cobalto|\b` + segKey + `\b|\b` + sciKey + `\b`)
	named := func(r map[string]any) bool { return names.MatchString(jsonString(r)) }
	before := map[string][]string{}
	seen := 0
	for _, p := range paths {
		r := e.fin.do("GET", p, nil, http.StatusOK)
		before[p] = centsOf(r)
		if named(r) {
			seen++
		}
	}
	if seen < 8 {
		t.Fatalf("la prova non tocca abbastanza strade: prima di riservare, il nome si legge in %d", seen)
	}
	for _, id := range []string{segID, sciID} {
		e.admin.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true}, http.StatusOK)
	}
	e.fin.do("GET", "/api/v1/elements/"+segKey, nil, http.StatusNotFound)
	for _, p := range paths {
		r := e.fin.do("GET", p, nil, http.StatusOK)
		if named(r) {
			t.Errorf("%s mostra la richiesta riservata: %s", p, jsonString(r))
		}
		if got := centsOf(r); !slices.Equal(got, before[p]) {
			t.Errorf("%s: gli importi sono cambiati\nprima: %v\ndopo:  %v", p, before[p], got)
		}
	}
	// La ricerca nei costi non trova il testo che non mostra; il dettaglio del budget resta chiuso.
	if n := len(e.fin.do("GET", "/api/v1/finance/costs?q=cobalto", nil, http.StatusOK)["items"].([]any)); n != 0 {
		t.Errorf("cercando il testo nascosto si trovano %d costi", n)
	}
	e.fin.do("GET", "/api/v1/finance/budgets/"+segB, nil, http.StatusNotFound)
	// La voce c'è e si dichiara riservata.
	hidden := 0
	for _, it := range e.fin.do("GET", "/api/v1/finance/budgets?all=true", nil, http.StatusOK)["items"].([]any) {
		if m := it.(map[string]any); m["restricted"] == true && m["element_title"] == "" && m["element_key"] == "" {
			hidden++
		}
	}
	if hidden != 2 {
		t.Errorf("budget dichiarati riservati: %d", hidden)
	}
	if e.tree(e.fin, period)["Voce riservata"] == nil {
		t.Error("nell'albero dei budget manca il nodo «Voce riservata»")
	}
	// L'amministratore e chi è nell'elenco leggono i nomi come prima.
	e.admin.do("PUT", "/api/v1/elements/"+segID+"/confidential", map[string]any{"on": true, "members": []string{e.fin.member}}, http.StatusOK)
	for _, p := range []string{"/api/v1/finance/costs", "/api/v1/finance/work-logs", "/api/v1/budget/tree?period_id=" + period, "/api/v1/budget/transfers"} {
		if !named(e.admin.do("GET", p, nil, http.StatusOK)) || !named(e.fin.do("GET", p, nil, http.StatusOK)) {
			t.Errorf("%s: chi può vedere la richiesta non ne legge il nome", p)
		}
	}
}

// Punto 2. Le pagine di uno spazio riservato non si nominano né nella vista di crisi né nella scheda dell'evidenza.
func TestConfidentialityCrisisAndEvidence(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("rcri-"+time.Now().Format("150405.000"), ".", "")
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Riservatezza crisi", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision, grc.Provision, knowledge.Provision}}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"im": {Roles: []string{"incident_manager"}, Groups: []string{"Incident management"}},
		"co": {Roles: []string{"compliance_officer"}, Groups: []string{"Compliance"}, Units: []string{"compliance"}},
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
		Work: work.Register(eng), Risk: risk.Register(eng, ap), GRC: grc.Register(eng), Knowledge: knowledge.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, im, co := u("admin"), u("im"), u("co")
	has := func(r map[string]any, s string) bool {
		raw, _ := json.Marshal(r)
		return strings.Contains(string(raw), s)
	}

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nORD;Gestione ordini;critica\n"}, http.StatusOK)
	app := admin.do("GET", "/api/v1/elements/ORD", nil, http.StatusOK)["element"].(map[string]any)
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "SEC", "name": "Segreti", "access": "restricted"}, http.StatusCreated)
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documenti"}, http.StatusCreated)
	page := func(space, title string) string {
		key := admin.do("POST", "/api/v1/kb/spaces/"+space+"/pages", map[string]any{"title": title, "body": "testo"}, http.StatusCreated)["page"].(map[string]any)["key"].(string)
		admin.do("POST", "/api/v1/kb/pages/"+key+"/links", map[string]any{"element": app["key"]}, http.StatusOK)
		return key
	}
	// Quattro pagine riservate che verrebbero prima: non devono rubare il posto a quella che si può leggere.
	var secret string
	for i := 1; i <= 4; i++ {
		secret = page("SEC", fmt.Sprintf("Runbook cobalto %d", i))
	}
	open := page("DOC", "Guida operativa")
	inc := im.do("POST", "/api/v1/incidents", map[string]any{"title": "Pagamenti rifiutati", "description": "Errori.", "detected_at": time.Now().Add(-time.Hour).Format(time.RFC3339),
		"impacted": []string{app["key"].(string)}}, http.StatusCreated)["key"].(string)
	im.do("GET", "/api/v1/elements/"+secret, nil, http.StatusNotFound)
	c := im.do("GET", "/api/v1/incidents/"+inc+"/crisis", nil, http.StatusOK)
	if has(c, "cobalto") {
		t.Errorf("la vista di crisi nomina pagine di uno spazio riservato: %s", jsonString(c["applications"]))
	}
	if !has(c, open) {
		t.Errorf("la vista di crisi non mostra la pagina che si può leggere: %s", jsonString(c["applications"]))
	}
	if !has(admin.do("GET", "/api/v1/incidents/"+inc+"/crisis", nil, http.StatusOK), "cobalto") {
		t.Error("l'amministratore non vede le pagine nella vista di crisi")
	}
	// Fra le applicazioni che ne dipendono, una riservata non si nomina.
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;criticita\nMAG;Magazzino indaco;alta\nVET;Vetrina;alta\n"}, http.StatusOK)
	for _, code := range []string{"MAG", "VET"} {
		admin.do("POST", "/api/v1/architecture/relations", map[string]any{"type": "calls_api", "source": code, "target": "ORD"}, http.StatusCreated)
	}
	if c := im.do("GET", "/api/v1/incidents/"+inc+"/crisis", nil, http.StatusOK); !has(c, "indaco") || !has(c, "Vetrina") {
		t.Fatalf("la vista di crisi non elenca chi dipende dall'applicazione: %s", jsonString(c["applications"]))
	}
	mag := admin.do("GET", "/api/v1/elements/MAG", nil, http.StatusOK)["element"].(map[string]any)["id"].(string)
	admin.do("PUT", "/api/v1/elements/"+mag+"/confidential", map[string]any{"on": true, "members": []string{}}, http.StatusOK)
	if c := im.do("GET", "/api/v1/incidents/"+inc+"/crisis", nil, http.StatusOK); has(c, "indaco") || !has(c, "Vetrina") {
		t.Errorf("la vista di crisi nomina un'applicazione riservata: %s", jsonString(c["applications"]))
	}

	co.do("POST", "/api/v1/grc/starters/dora", map[string]any{"enable": true}, http.StatusCreated)
	ctl := co.do("POST", "/api/v1/grc/controls", map[string]any{"title": "Accessi", "text": "Revisione.", "frequency": "semiannual",
		"requirements": []any{map[string]any{"ref": "dora:Art. 9"}}}, http.StatusCreated)["key"].(string)
	evidence := func(pageKey, title string) string {
		return admin.do("POST", "/api/v1/grc/evidence", map[string]any{"controls": []string{ctl}, "kind": "knowledge_page", "title": title, "page": pageKey}, http.StatusCreated)["key"].(string)
	}
	evS, evO := evidence(secret, "Prova riservata"), evidence(open, "Prova aperta")
	co.do("GET", "/api/v1/elements/"+secret, nil, http.StatusNotFound)
	if r := co.do("GET", "/api/v1/grc/evidence/"+evS, nil, http.StatusOK); has(r, "cobalto") || has(r, secret+`"`) || r["page_restricted"] != true {
		t.Errorf("l'evidenza nomina la pagina riservata: %s", jsonString(r))
	}
	if r := co.do("GET", "/api/v1/grc/evidence/"+evO, nil, http.StatusOK); !has(r, open) || r["page_restricted"] == true {
		t.Errorf("l'evidenza non mostra la pagina che si può leggere: %s", jsonString(r))
	}
	if r := admin.do("GET", "/api/v1/grc/evidence/"+evS, nil, http.StatusOK); !has(r, "cobalto") {
		t.Errorf("l'amministratore non vede la pagina dell'evidenza: %s", jsonString(r))
	}
}

// Punto 3. La riservatezza la toglie solo chi l'ha messa, il responsabile dell'elemento o l'amministratore.
func TestRiservatezzaChiLaToglie(t *testing.T) {
	e := newOndata2(t, "rtog")
	add := func(name, role string) *user {
		if _, err := tenant.AddMember(e.ctx, e.d, tenant.MemberInput{TenantSlug: e.slug, Email: name + "@" + e.slug + ".test", Name: name, Password: testPassword, Roles: []string{role}}); err != nil {
			t.Fatal(err)
		}
		return login(t, e.srv.URL, name+"@"+e.slug+".test", testPassword)
	}
	altro, resp, incaricato := add("altro", "editor"), add("resp", "editor"), add("incaricato", "editor")
	r := e.ed.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Segreta cobalto"}, http.StatusCreated)
	id, key := r["id"].(string), r["key"].(string)
	url := "/api/v1/elements/" + id + "/confidential"
	list := []string{altro.member, resp.member, incaricato.member}
	on := func(u *user) { u.do("PUT", url, map[string]any{"on": true, "members": list}, http.StatusOK) }
	off := func(u *user, want int) { u.do("PUT", url, map[string]any{"on": false}, want) }
	conf := func(u *user) map[string]any {
		return e.obj(u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["confidential"])
	}
	exec := func(sql string, args ...any) {
		if _, err := e.d.Owner.Exec(e.ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}

	on(e.ed)
	// Chi la vede e può modificarla cambia l'elenco, come prima, ma non la toglie.
	on(altro)
	if c := conf(altro); c["can_edit"] != true || c["can_remove"] != false {
		t.Errorf("permessi di chi è solo nell'elenco: %v", c)
	}
	off(altro, http.StatusForbidden)
	if c := conf(altro); c["on"] != true {
		t.Fatalf("la riservatezza è stata tolta da chi non può: %v", c)
	}
	// Chi l'ha messa.
	if c := conf(e.ed); c["can_remove"] != true {
		t.Errorf("permessi di chi l'ha messa: %v", c)
	}
	off(e.ed, http.StatusOK)
	// Se poi la rimette un altro, chi l'aveva messa prima non la toglie più.
	on(e.admin)
	off(e.ed, http.StatusForbidden)
	// Il responsabile: chi ha un ruolo di responsabilità sull'elemento, o chi ce l'ha assegnato.
	off(resp, http.StatusForbidden)
	exec(`insert into role_assignments (tenant_id, element_id, role_id, member_id) select $1, $2, id, $3 from roles where tenant_id = $1 and key = 'demand_manager'`, e.tid, id, resp.member)
	off(resp, http.StatusOK)
	on(e.admin)
	off(incaricato, http.StatusForbidden)
	exec(`update elements set assignee_id = $3 where tenant_id = $1 and id = $2`, e.tid, id, incaricato.member)
	off(incaricato, http.StatusOK)
	// L'amministratore sempre, anche se l'ha messa un altro.
	on(e.ed)
	off(e.admin, http.StatusOK)
}

// Punto 4. Chi non vede un elemento riservato non viene a sapere nemmeno che qualcuno ci sta lavorando; e a
// nessuno l'avviso dice quale elemento è cambiato né chi l'ha cambiato.
func TestRiservatezzaEventi(t *testing.T) {
	e := newOndata2(t, "revt")
	if _, err := tenant.AddMember(e.ctx, e.d, tenant.MemberInput{TenantSlug: e.slug, Email: "elenco@" + e.slug + ".test", Name: "elenco", Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	elenco := login(t, e.srv.URL, "elenco@"+e.slug+".test", testPassword)
	mk := func(title string) (string, string) {
		r := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": title}, http.StatusCreated)
		return r["id"].(string), r["key"].(string)
	}
	segID, segKey := mk("Segreta cobalto")
	apID, apKey := mk("Aperta")
	e.admin.do("PUT", "/api/v1/elements/"+segID+"/confidential", map[string]any{"on": true, "members": []string{elenco.member}}, http.StatusOK)

	listen := func(u *user) <-chan string {
		ctx, cancel := context.WithCancel(e.ctx)
		t.Cleanup(cancel)
		req, _ := http.NewRequestWithContext(ctx, "GET", e.srv.URL+"/api/v1/events", nil)
		resp, err := u.c.Do(req)
		if err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("flusso di eventi: %v %v", err, resp)
		}
		out := make(chan string, 32)
		go func() {
			defer resp.Body.Close()
			for sc := bufio.NewScanner(resp.Body); sc.Scan(); {
				if s, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
					out <- s
				}
			}
		}()
		return out
	}
	next := func(ch <-chan string) string {
		select {
		case s := <-ch:
			return s
		case <-time.After(3 * time.Second):
			return ""
		}
	}
	fuori, inside := listen(e.ed), listen(elenco)

	// Due modifiche alla riservata (per identificativo e per chiave), poi una diversa all'aperta.
	for _, ref := range []string{segID, segKey} {
		e.admin.do("POST", "/api/v1/work/elements/"+ref+"/time", map[string]any{"hours": 1}, http.StatusCreated)
	}
	e.admin.do("POST", "/api/v1/elements/"+apID+"/comments", map[string]any{"body": "ciao"}, http.StatusCreated)
	first := next(fuori)
	if first == "" || strings.Contains(first, "/work/elements/") {
		t.Errorf("chi non vede la riservata ne riceve gli avvisi: %q", first)
	}
	var got []string
	for range 3 {
		got = append(got, next(inside))
	}
	if n := strings.Count(strings.Join(got, " "), "/work/elements/"); n != 2 {
		t.Errorf("chi vede la riservata non ne riceve gli avvisi: %q", got)
	}
	for _, ev := range append(got, first) {
		for _, s := range []string{segID, segKey, apID, apKey, e.admin.member, `"actor"`} {
			if strings.Contains(ev, s) {
				t.Errorf("l'avviso dice troppo (%s): %s", s, ev)
			}
		}
	}
	// Quando la riservatezza cambia, chi perde o riprende la vista ricarica: l'avviso arriva, ma non dice di che cosa.
	e.admin.do("PUT", "/api/v1/elements/"+segID+"/confidential", map[string]any{"on": false}, http.StatusOK)
	if ev := next(fuori); ev == "" || strings.Contains(ev, "confidential") || strings.Contains(ev, segID) {
		t.Errorf("avviso di un cambio di riservatezza: %q", ev)
	}
}

// Punto 5. Chi ha lavorato quanto su un elemento si vede come nel report delle ore: le proprie, quelle del team che
// si guida, o tutte. Il totale dell'elemento resta per tutti.
func TestRiservatezzaOreElemento(t *testing.T) {
	e := newOndata2(t, "rore")
	add := func(name string) *user {
		if _, err := tenant.AddMember(e.ctx, e.d, tenant.MemberInput{TenantSlug: e.slug, Email: name + "@" + e.slug + ".test", Name: name, Password: testPassword, Roles: []string{"editor"}}); err != nil {
			t.Fatal(err)
		}
		return login(t, e.srv.URL, name+"@"+e.slug+".test", testPassword)
	}
	altro, guida := add("altro"), add("guida")
	key := e.admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Con ore"}, http.StatusCreated)["key"].(string)
	url := "/api/v1/work/elements/" + key + "/time"
	e.ed.do("POST", url, map[string]any{"hours": 2, "text": "Visita dal medico"}, http.StatusCreated)
	altro.do("POST", url, map[string]any{"hours": 1}, http.StatusCreated)
	team := e.admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/work/teams/"+team+"/members", map[string]any{"member_id": guida.member, "lead": true}, http.StatusOK)
	e.admin.do("PUT", "/api/v1/work/teams/"+team+"/members", map[string]any{"member_id": e.ed.member}, http.StatusOK)
	for name, c := range map[string]struct {
		u       *user
		who     []string // di chi legge le ore
		partial bool
	}{
		"chi ha lavorato":   {altro, []string{altro.member}, true},
		"chi guida il team": {guida, []string{e.ed.member}, true},
		"amministratore":    {e.admin, []string{altro.member, e.ed.member}, false},
	} {
		r := c.u.do("GET", url, nil, http.StatusOK)
		var who []string
		for _, x := range e.list(r["entries"]) {
			who = append(who, e.obj(x)["member_id"].(string))
		}
		slices.Sort(who)
		slices.Sort(c.who)
		if !slices.Equal(who, c.who) || r["minutes"] != 180.0 || r["total_minutes"] != 180.0 || r["partial"] != c.partial {
			t.Errorf("%s: %s", name, jsonString(r))
		}
		// La storia dell'elemento dice le stesse ore, con i minuti: stessa regola.
		var hist []string
		for _, x := range e.list(c.u.do("GET", "/api/v1/elements/"+key+"/activity", nil, http.StatusOK)["items"]) {
			if a := e.obj(x); a["kind"] == "work" && a["field_key"] == "time" {
				hist = append(hist, a["actor_id"].(string))
			}
		}
		slices.Sort(hist)
		if !slices.Equal(hist, c.who) {
			t.Errorf("%s: nella storia le ore di %v, attese %v", name, hist, c.who)
		}
	}
}

// Punto 6. Le decisioni fuori seduta da ratificare non nominano un elemento riservato a chi non lo vede; nell'ordine
// del giorno della seduta, invece, entrano lo stesso.
func TestRiservatezzaRatifica(t *testing.T) {
	c := newComitatiEnv(t, "rrat")
	url := "/api/v1/governance/bodies/" + c.bodyID
	c.admin.do("PATCH", url, map[string]any{"name": "Comitato investimenti", "kind": "investment_committee",
		"chair_id": c.chair, "secretary_id": c.seg.member, "quorum": 1, "ratify_offsession": true,
		"members": []any{map[string]any{"member_id": c.mem.member}, map[string]any{"member_id": c.seg.member, "voting": false}}}, http.StatusOK)
	offSession := func(title string) (id, key string) {
		id, key = c.toApproval(title, 300)
		c.toCommittee(key)
		c.admin.do("POST", "/api/v1/approvals/steps/"+c.obj(c.steps(key)[2])["id"].(string)+"/decision", map[string]any{"decision": "approved", "comment": "Urgente"}, http.StatusNoContent)
		return id, key
	}
	segID, segKey := offSession("Fusione cobalto")
	_, apKey := offSession("Portale fornitori")
	keys := func(u *user) (out []string) {
		for _, x := range c.list(u.do("GET", url+"/to-ratify", nil, http.StatusOK)["items"]) {
			out = append(out, c.obj(x)["element_key"].(string))
		}
		return out
	}
	if got := keys(c.mem); !slices.Equal(got, []string{segKey, apKey}) {
		t.Fatalf("prima di riservare si vedono tutte e due: %v", got)
	}
	c.admin.do("PUT", "/api/v1/elements/"+segID+"/confidential", map[string]any{"on": true}, http.StatusOK)
	c.mem.do("GET", "/api/v1/elements/"+segKey, nil, http.StatusNotFound)
	if got := keys(c.mem); !slices.Equal(got, []string{apKey}) {
		t.Errorf("chi non vede la riservata la trova tra quelle da ratificare: %v", got)
	}
	for _, u := range []*user{c.admin, c.spo} { // lo sponsor è tra gli stakeholder
		if got := keys(u); !slices.Equal(got, []string{segKey, apKey}) {
			t.Errorf("chi vede la riservata non la trova tra quelle da ratificare: %v", got)
		}
	}
	if got := ratifyList(t, testDB, c.e.tenantID, c.bodyID); len(got) != 2 {
		t.Errorf("nell'ordine del giorno devono entrare tutte e due: %+v", got)
	}
}

// Chiudendo un periodo il nodo si riporta nel successivo con la sua nota, anche se chi chiude non la può leggere.
func TestRiservatezzaFinanzaRiporto(t *testing.T) {
	e := newBudgetEnv(t, "rrip")
	period, ids := e.baseTree()
	_, segID := e.request("Fusione cobalto")
	node := e.alloc(e.fin, period, ids["dev"], map[string]any{"element_id": segID, "amount_cents": 3_000_000, "note": "Serve per cobalto"}, http.StatusCreated)["id"].(string)
	e.admin.do("PUT", "/api/v1/elements/"+segID+"/confidential", map[string]any{"on": true}, http.StatusOK)
	e.fin.do("PATCH", "/api/v1/budget/allocations/"+node, map[string]any{"end_policy": "carry"}, http.StatusOK)
	next := e.periods(e.fiscalYear("2027", "2027-01-01", "2027-12-31", 100_000_000))
	e.fin.do("POST", "/api/v1/budget/periods/"+period+"/close", map[string]any{"approve_carry": true}, http.StatusOK)
	var note string
	if err := e.d.Owner.QueryRow(context.Background(), `select note from budget_allocations where tenant_id = $1 and period_id = $2 and element_id = $3`,
		e.tenantID, next[0]["id"], segID).Scan(&note); err != nil || note != "Serve per cobalto" {
		t.Fatalf("nota del nodo riportato: %q %v", note, err)
	}
}

// Gli usi vicini con lo stesso difetto: le prenotazioni di una seduta, il registro delle automazioni, gli avvisi che
// portano l'elemento solo nel contenuto (budget superato).
func TestRiservatezzaUsiVicini(t *testing.T) {
	a := newAgendaEnv(t, "rvic")
	ctx := context.Background()
	mid := a.publish()[0]
	id, key := a.request("Fusione cobalto")
	a.dm.do("POST", "/api/v1/governance/meetings/"+mid+"/bookings", map[string]any{"element": key}, http.StatusCreated)
	pa := a.e.member("processi", tenant.MemberInput{Roles: []string{"process_admin"}})
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := testDB.Owner.Exec(ctx, sql, append([]any{a.e.tenantID}, args...)...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`insert into automation_log (tenant_id, rule_key, rule_name, element_id, status) values ($1, 'r1', 'Regola', $2, 'applied')`, id)
	for _, m := range []string{a.seg.member, a.dm.member} {
		exec(`insert into notifications (tenant_id, member_id, kind, payload) values ($1, $2, 'budget', jsonb_build_object('event', 'budget_overrun', 'element_id', $3::text, 'key', $4::text, 'title', 'Fusione cobalto'))`, m, id, key)
	}
	named := func(u *user, path string) bool {
		return strings.Contains(jsonString(u.do("GET", path, nil, http.StatusOK)), "cobalto")
	}
	unread := func(u *user) float64 {
		return u.do("GET", "/api/v1/notifications/count", nil, http.StatusOK)["unread"].(float64)
	}
	const slots, runs, notices = "/api/v1/governance/slots?from=2027-01-01", "/api/v1/automation/runs", "/api/v1/notifications"
	before := unread(a.seg)
	for _, x := range []struct {
		u    *user
		path string
	}{{a.seg, slots}, {pa, runs}, {a.seg, notices}} {
		if !named(x.u, x.path) {
			t.Fatalf("%s: prima di riservare il nome si legge", x.path)
		}
	}
	a.admin.do("PUT", "/api/v1/elements/"+id+"/confidential", map[string]any{"on": true}, http.StatusOK)
	for _, u := range []*user{a.seg, pa} {
		u.do("GET", "/api/v1/elements/"+key, nil, http.StatusNotFound)
	}
	for _, x := range []struct {
		u    *user
		path string
	}{{a.seg, slots}, {pa, runs}, {a.seg, notices}} {
		if named(x.u, x.path) {
			t.Errorf("%s nomina la richiesta riservata", x.path)
		}
	}
	if n := unread(a.seg); before == 0 || n != 0 { // parlavano tutti della richiesta
		t.Errorf("avvisi da leggere: %v, prima %v", n, before)
	}
	if !named(a.admin, runs) || !named(a.dm, notices) {
		t.Error("chi vede la richiesta non ne legge più il nome")
	}
}

// La fotografia di una campagna resta intera, con i suoi totali, ma la richiesta riservata non si nomina.
func TestRiservatezzaFotografiaCampagna(t *testing.T) {
	c := newCampEnv(t)
	c.request("Fusione cobalto", c.alfa, 30000)
	c.request("Portale", c.alfa, 30000)
	c.camp = c.admin.do("POST", "/api/v1/demand/campaigns", map[string]any{"fiscal_year_id": c.fy, "title": "Campagna 2027", "group_field": "programma_demand"}, http.StatusCreated)["id"].(string)
	base := "/api/v1/demand/campaigns/" + c.camp
	c.admin.do("POST", base+"/candidates", map[string]any{"all": true}, http.StatusOK)
	c.admin.do("POST", base+"/open", nil, http.StatusOK)
	pm := c.e.member("portfoliomanager", tenant.MemberInput{Roles: []string{"portfolio_manager"}})
	b := c.admin.do("POST", base+"/baseline", map[string]any{}, http.StatusCreated)["id"].(string)
	c.admin.do("PUT", "/api/v1/elements/"+c.ids["Fusione cobalto"]+"/confidential", map[string]any{"on": true}, http.StatusOK)
	pm.do("GET", "/api/v1/elements/"+c.keys["Fusione cobalto"], nil, http.StatusNotFound)
	d := pm.do("GET", base+"/baselines/"+b, nil, http.StatusOK)
	if s := jsonString(d); strings.Contains(s, "cobalto") || strings.Contains(s, c.keys["Fusione cobalto"]+`"`) || len(d["rows"].([]any)) != 2 || i64(d["total_cents"]) != 60000 {
		t.Errorf("fotografia per chi non vede la riservata: %s", s)
	}
	if !strings.Contains(jsonString(c.admin.do("GET", base+"/baselines/"+b, nil, http.StatusOK)), "cobalto") {
		t.Error("l'amministratore non legge il nome nella fotografia")
	}
}
