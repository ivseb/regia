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
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/devsecops"
	"regia/internal/modules/governance"
	"regia/internal/modules/requirements"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Deroghe ed eccezioni uniformi, lato vulnerabilità: classi con durata massima, rinnovo con numero massimo,
// organo per classe con «Chi approva» (condizione sulla classe), piano di rimedio con tappe, tappa in ritardo con
// un solo avviso, coda unica con i filtri, e la ratifica in seduta della decisione presa fuori seduta.
// (Le deroghe ai requisiti stanno in TestRequirements.)
func TestDerogheUniformiEccezioni(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "der-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Deroghe", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision})
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string, in tenant.MemberInput) {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	add("dm", tenant.MemberInput{Roles: []string{"editor"}})
	add("lead", tenant.MemberInput{Roles: []string{"viewer"}})
	add("lettore", tenant.MemberInput{Roles: []string{"viewer"}})
	add("pres", tenant.MemberInput{Roles: []string{"viewer"}})

	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	work.Register(eng)
	dso := devsecops.Register(eng, nil)
	rq := requirements.Register(eng, ap)
	var clock atomic.Int64
	setTime := func(day string) {
		x, _ := time.Parse(time.DateOnly, day)
		clock.Store(x.Add(9 * time.Hour).Unix())
	}
	setTime("2026-12-01")
	now := func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	dso.Now, rq.Now = now, now
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Devsecops: dso, Requirements: rq,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, dm, lead, lettore, pres := u("admin"), u("dm"), u("lead"), u("lettore"), u("pres")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	const V = "/api/v1/devsecops/vuln"

	// --- Catalogo e rilevazioni: ORD (critica) con una vulnerabilità alta, WEB (media) con una media e una bassa.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": lead.member}, http.StatusCreated)
	vetrina := admin.do("POST", "/api/v1/teams", map[string]any{"name": "Vetrina", "lead_id": dm.member}, http.StatusCreated)["id"].(string)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;critica;sì;personali;Ordini;Commercio elettronico\n" +
		"WEB;Vetrina web;media;no;pubblici;Vetrina;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	apps := map[string]map[string]any{}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		apps[obj(a)["code"].(string)] = obj(a)
	}
	ordKey, webKey := apps["ORD"]["key"].(string), apps["WEB"]["key"].(string)
	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	match := func(id, sev, pkg, ver string) map[string]any {
		return map[string]any{"vulnerability": map[string]any{"id": id, "severity": sev},
			"artifact": map[string]any{"name": pkg, "version": ver, "type": "npm", "purl": "pkg:npm/" + pkg + "@" + ver}}
	}
	for _, svc := range []map[string]any{
		{"name": "orders-api", "repository": "shop/orders-api", "application": "ORD"},
		{"name": "shop-web", "repository": "shop/shop-web", "application": "WEB"}} {
		push("releases", map[string]any{"service": svc, "version": "1.4.0", "environment": "prod", "at": "2026-11-20T09:00:00Z"})
		var ms []any
		if svc["application"] == "ORD" {
			ms = []any{match("CVE-2026-41002", "High", "express", "4.19.2")}
		} else {
			ms = []any{match("CVE-2026-41010", "Medium", "react", "18.2.0"), match("CVE-2026-41011", "Low", "nginx", "1.25.0")}
		}
		push("vuln-reports", map[string]any{"service": svc, "version": "1.4.0", "scanned_at": "2026-11-20T08:10:00Z", "report": map[string]any{"matches": ms}})
	}
	idOf := map[string]string{}
	for _, x := range list(admin.do("GET", V+"/items?stage=all", nil, http.StatusOK)["items"]) {
		idOf[obj(x)["cve"].(string)] = obj(x)["id"].(string)
	}
	highID, medID, lowID := idOf["CVE-2026-41002"], idOf["CVE-2026-41010"], idOf["CVE-2026-41011"]
	if highID == "" || medID == "" || lowID == "" {
		t.Fatalf("vulnerabilità: %v", idOf)
	}

	// --- L'organo che decide i piani: il comitato, con una presidente che decide anche fuori seduta e ratifica.
	body := obj(list(admin.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"])[0])
	bodyID := body["id"].(string)
	admin.do("PATCH", "/api/v1/governance/bodies/"+bodyID, map[string]any{"name": "Comitato rischi", "kind": "investment_committee",
		"chair_id": pres.member, "quorum": 1, "ratify_offsession": true, "members": []any{map[string]any{"member_id": dm.member}}}, http.StatusOK)
	if b := obj(list(admin.do("GET", "/api/v1/governance/bodies", nil, http.StatusOK)["items"])[0]); b["ratify_offsession"] != true {
		t.Fatalf("impostazione ratify_offsession non salvata: %v", b)
	}
	// Chi approva: i piani della classe «piano_alte» vanno al comitato, il resto a lead.
	rules := []any{
		map[string]any{"when": map[string]any{"if": "classe_deroga: piano_alte"}, "steps": []any{map[string]any{"approvers": []any{map[string]any{"body": "investment_committee"}}}}},
		map[string]any{"when": map[string]any{"risk_lte": 4}, "steps": []any{map[string]any{"approvers": []any{map[string]any{"member": lead.member}}}}},
	}
	admin.do("PUT", V+"/config/exception-policy", map[string]any{"rules": rules}, http.StatusOK)

	// --- Classi: chi non amministra non le crea; la chiave e la condizione si controllano.
	std := map[string]any{"key": "eccezione_standard", "name": "Eccezione ordinaria", "applies_to": []string{"vulnerabilita"}, "condition": "tipo: vulnerabilita",
		"max_days": 60, "max_renewals": 1, "notice_days": 14, "source": "Politica interna sulle vulnerabilità"}
	dm.do("POST", "/api/v1/waiver-classes", std, http.StatusForbidden)
	admin.do("POST", "/api/v1/waiver-classes", map[string]any{"key": "x", "name": "Cond", "applies_to": []string{"vulnerabilita"}, "condition": "gravita: >", "max_days": 10}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/waiver-classes", map[string]any{"key": "x", "name": "Tipo", "applies_to": []string{"altro"}, "max_days": 10}, http.StatusUnprocessableEntity)
	admin.do("POST", "/api/v1/waiver-classes", std, http.StatusCreated)
	admin.do("POST", "/api/v1/waiver-classes", map[string]any{"key": "piano_alte", "name": "Piano di rimedio per le alte", "applies_to": []string{"piano_rimedio"},
		"condition": "gravita: high, critical", "max_days": 365, "max_renewals": 1, "notice_days": 30, "body_kind": "investment_committee", "ratify_in_meeting": true,
		"source": "Politica interna, 4.3"}, http.StatusCreated)
	if n := len(list(admin.do("GET", "/api/v1/waiver-classes", nil, http.StatusOK)["items"])); n != 2 {
		t.Fatalf("classi: %d %v", n, admin.do("GET", "/api/v1/waiver-classes", nil, http.StatusOK))
	}

	stepOf := func(u *user, key string) string {
		t.Helper()
		for _, a := range list(u.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["approvals"]) {
			if obj(a)["status"] != "pending" {
				continue
			}
			for _, s := range list(obj(a)["steps"]) {
				if obj(s)["decision"] == "pending" {
					return obj(s)["id"].(string)
				}
			}
		}
		t.Fatalf("nessun passo attivo su %s", key)
		return ""
	}
	decide := func(u *user, key string) {
		t.Helper()
		u.do("POST", "/api/v1/approvals/steps/"+stepOf(u, key)+"/decision", map[string]any{"decision": "approved", "comment": "Va bene"}, http.StatusNoContent)
	}
	day := func(offset int) string { return mustDay("2026-12-01").AddDate(0, 0, offset).Format(time.DateOnly) }

	// --- Eccezione ordinaria: la classe fissa 60 giorni; la prima approvazione è di lead.
	exc := map[string]any{"ids": []string{medID}, "reason": "Componente non raggiungibile dall'esterno", "until": day(90)}
	dm.do("POST", V+"/exceptions", exc, http.StatusUnprocessableEntity) // oltre i 60 giorni della classe
	exc["until"] = day(30)
	ev1 := obj(list(dm.do("POST", V+"/exceptions", exc, http.StatusCreated)["items"])[0])
	if ev1["key"] != "EV-1" || ev1["class_key"] != "eccezione_standard" || ev1["kind"] != "eccezione" || ev1["renewal_count"] != 0.0 || ev1["max_renewals"] != 1.0 {
		t.Fatalf("eccezione ordinaria: %s", jsonString(ev1))
	}
	decide(lead, webKey)

	// --- Piano di rimedio: solo per le alte, con tappe dentro la data obiettivo; l'approvazione va al comitato per classe.
	plan := func(ids []string, until string, steps []any) map[string]any {
		return map[string]any{"ids": ids, "kind": "piano_rimedio", "reason": "Serve una migrazione del framework in tre tempi", "until": until,
			"compensating": "Regola sul firewall applicativo", "steps": steps}
	}
	stepsOK := []any{
		map[string]any{"action": "Provare l'aggiornamento in collaudo", "due": day(60), "owner": lead.member},
		map[string]any{"action": "Rilasciare in produzione", "due": day(200)},
	}
	dm.do("POST", V+"/exceptions", plan([]string{lowID}, day(300), stepsOK), http.StatusUnprocessableEntity) // una bassa non vale un piano
	dm.do("POST", V+"/exceptions", plan([]string{highID}, day(300), nil), http.StatusUnprocessableEntity)    // senza tappe
	dm.do("POST", V+"/exceptions", plan([]string{highID}, day(300), []any{map[string]any{"action": "Tardi", "due": day(400)}}), http.StatusUnprocessableEntity)
	dm.do("POST", V+"/exceptions", map[string]any{"ids": []string{highID}, "kind": "boh", "reason": "x", "until": day(30)}, http.StatusUnprocessableEntity)
	ev2 := obj(list(dm.do("POST", V+"/exceptions", plan([]string{highID}, day(300), stepsOK), http.StatusCreated)["items"])[0])
	if ev2["key"] != "EV-2" || ev2["kind"] != "piano_rimedio" || ev2["class_key"] != "piano_alte" || len(list(ev2["steps"])) != 2 || ev2["status"] != "pending" {
		t.Fatalf("piano di rimedio: %s", jsonString(ev2))
	}
	if w := list(ev2["waiting"]); len(w) != 1 || !strings.Contains(w[0].(string), "Comitato") {
		t.Fatalf("il piano delle alte aspetta il comitato, non lead: %v", ev2["waiting"])
	}

	// --- Ratifica: la presidente decide il piano fuori seduta; compare tra le decisioni da ratificare.
	if got := ratifyList(t, d, ten.TenantID, bodyID); len(got) != 0 {
		t.Fatalf("niente da ratificare prima della decisione: %v", got)
	}
	pres.do("POST", "/api/v1/approvals/steps/"+stepOf(pres, ordKey)+"/decision", map[string]any{"decision": "approved", "comment": "Urgente, lo ratificate in seduta"}, http.StatusNoContent)
	got := ratifyList(t, d, ten.TenantID, bodyID)
	if len(got) != 1 || got[0].ElementKey != ordKey || len(got[0].Numbers) != 1 || got[0].Numbers[0] != "EV-2" || len(got[0].Steps) != 1 ||
		got[0].Steps[0].Decision != "approved" || got[0].Steps[0].DecidedBy != "pres" {
		t.Fatalf("da ratificare: %+v", got)
	}
	view := admin.do("GET", "/api/v1/governance/bodies/"+bodyID+"/to-ratify", nil, http.StatusOK)
	if len(list(view["items"])) != 1 {
		t.Fatalf("vista «Da ratificare»: %v", view)
	}
	meeting := admin.do("POST", "/api/v1/governance/meetings", map[string]any{"body_id": bodyID, "scheduled_at": "2026-12-15T15:00:00+01:00"}, http.StatusCreated)["id"].(string)
	if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return governance.RecordRatification(ctx, tx, engine.Actor{MemberID: pres.member}, meeting, got[0].ElementID, governance.NotRatified, "Il piano è troppo lungo")
	}); err != nil {
		t.Fatal(err)
	}
	if got := ratifyList(t, d, ten.TenantID, bodyID); len(got) != 0 {
		t.Fatalf("dopo la ratifica non c'è più nulla da ratificare: %v", got)
	}
	var outcome, decision string
	var ratifiedIn *string
	if err := d.Owner.QueryRow(ctx, `select ratification_outcome, ratified_meeting_id::text, decision from approval_steps where tenant_id = $1 and ratification_outcome is not null`,
		ten.TenantID).Scan(&outcome, &ratifiedIn, &decision); err != nil || outcome != "not_ratified" || ratifiedIn == nil || *ratifiedIn != meeting || decision != "approved" {
		t.Fatalf("passo dopo la non ratifica (resta approvato): %s %v %s %v", outcome, ratifiedIn, decision, err)
	}
	// La non ratifica non annulla: il piano vale ancora; lascia il fatto, un'attività, una notifica al richiedente e l'audit.
	if v := list(admin.do("GET", V+"/exceptions?status=approved", nil, http.StatusOK)["items"]); len(v) != 2 {
		t.Fatalf("il piano deve restare in vigore: %v", v)
	}
	if r := admin.do("POST", "/api/v1/conditions/check", map[string]any{"condition": "ratifica_negata: sì", "element": ordKey}, http.StatusOK); r["result"] != true {
		t.Fatalf("fatto ratifica_negata: %v", r["facts"])
	}
	if r := admin.do("POST", "/api/v1/conditions/check", map[string]any{"condition": "ratifica_negata: sì", "element": webKey}, http.StatusOK); r["result"] == true {
		t.Fatal("ratifica_negata non vale per un'altra applicazione")
	}
	var n int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action = 'governance.ratification.not_ratified'`, ten.TenantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit della ratifica: %d %v", n, err)
	}
	if err := d.Owner.QueryRow(ctx, `select count(*) from notifications where tenant_id = $1 and kind = 'approval' and payload->>'event' = 'not_ratified'`, ten.TenantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("notifica al richiedente: %d %v", n, err)
	}
	if err := d.Owner.QueryRow(ctx, `select count(*) from activities a join elements e on e.id = a.element_id where e.ref = $1 and a.kind = 'ratification'`, ordKey).Scan(&n); err != nil || n != 1 {
		t.Fatalf("attività sull'elemento: %d %v", n, err)
	}

	// --- Rinnovo dell'eccezione: fuori dal preavviso no; dentro sì, una sola volta; la vecchia vale finché la nuova non è decisa.
	renew := func(u *user, id string, until string, want int) map[string]any {
		t.Helper()
		return u.do("POST", V+"/exceptions/"+id+"/renew", map[string]any{"reason": "La correzione slitta alla prossima versione", "until": until}, want)
	}
	renew(dm, ev1["id"].(string), day(60), http.StatusUnprocessableEntity) // 30 giorni alla scadenza, il preavviso è 14
	setTime(day(19))                                                       // 2026-12-20: mancano 11 giorni
	renew(lettore, ev1["id"].(string), day(70), http.StatusForbidden)
	renew(dm, ev1["id"].(string), day(100), http.StatusUnprocessableEntity) // oltre i 60 giorni della classe dal rinnovo
	ev1ID := ev1["id"].(string)
	ev3 := renew(dm, ev1ID, day(70), http.StatusCreated)
	if ev3["key"] != "EV-3" || ev3["renewal_of"] != "EV-1" || ev3["renewal_count"] != 1.0 || ev3["class_key"] != "eccezione_standard" || ev3["status"] != "pending" {
		t.Fatalf("rinnovo dell'eccezione: %s", jsonString(ev3))
	}
	renew(dm, ev1ID, day(70), http.StatusUnprocessableEntity) // un rinnovo è già in corso
	byCVE := func(cve string) map[string]any {
		t.Helper()
		for _, x := range list(admin.do("GET", V+"/items?stage=all&q="+cve, nil, http.StatusOK)["items"]) {
			if obj(x)["cve"] == cve {
				return obj(x)
			}
		}
		t.Fatalf("vulnerabilità %s non trovata", cve)
		return nil
	}
	if w := byCVE("CVE-2026-41010"); w["exception"] != "EV-1" || w["stage"] != "exception" {
		t.Fatalf("la vecchia eccezione vale finché il rinnovo non è deciso: %s", jsonString(w))
	}
	decide(lead, webKey)
	if w := byCVE("CVE-2026-41010"); w["exception"] != "EV-3" || w["stage"] != "exception" {
		t.Fatalf("la vulnerabilità passa al rinnovo: %s", jsonString(w))
	}
	if l := list(admin.do("GET", V+"/exceptions?status=renewed", nil, http.StatusOK)["items"]); len(l) != 1 || obj(l[0])["key"] != "EV-1" || obj(l[0])["renewed_by"] != "EV-3" {
		t.Fatalf("eccezione rinnovata: %v", l)
	}

	// --- Coda unica: eccezione, piano e le sue due tappe, con i filtri.
	queue := func(u *user, query string) (items []map[string]any, counts map[string]any) {
		t.Helper()
		r := u.do("GET", "/api/v1/deadlines"+query, nil, http.StatusOK)
		for _, x := range list(r["items"]) {
			items = append(items, obj(x))
		}
		return items, obj(r["counts"])
	}
	// Lettura per modulo (rbac/reads.go). La coda intera la legge chi legge le vulnerabilità (il demand manager,
	// un Editor). Il referente del team Ordini è un Lettore: rivede eccezioni, piani e tappe del suo team (qui il
	// piano EV-2 con le sue due tappe, su ORD) e non quelle degli altri (EV-3 è su WEB, del team Vetrina). Nella
	// pagina delle vulnerabilità trova quelle del suo team, anche senza assegnatario, e le apre.
	teamQueue := func(u *user) []string {
		l, _ := queue(u, "")
		var out []string
		for _, it := range l {
			out = append(out, it["key"].(string))
		}
		slices.Sort(out)
		return out
	}
	vulnsOf := func(u *user) (apps map[string]int, ids map[string]string) {
		apps, ids = map[string]int{}, map[string]string{}
		for _, x := range list(u.do("GET", V+"/items?stage=all&limit=200", nil, http.StatusOK)["items"]) {
			k, _ := obj(x)["application_key"].(string)
			apps[k]++
			ids[k] = obj(x)["id"].(string)
		}
		return apps, ids
	}
	_, anyID := vulnsOf(admin)
	if anyID[ordKey] == "" || anyID[webKey] == "" {
		t.Fatalf("servono vulnerabilità su tutte e due le applicazioni: %v", anyID)
	}
	if got := teamQueue(lead); !slices.Equal(got, []string{"EV-2", "EV-2 · tappa 1", "EV-2 · tappa 2"}) {
		t.Fatalf("coda del referente di Ordini: %v", got)
	}
	if apps, _ := vulnsOf(lead); apps[ordKey] == 0 || len(apps) != 1 {
		t.Fatalf("il referente di Ordini vede le vulnerabilità del suo team e solo quelle: %v", apps)
	}
	lead.do("GET", V+"/items/"+anyID[ordKey], nil, http.StatusOK)
	lead.do("GET", V+"/items/"+anyID[webKey], nil, http.StatusNotFound)
	// Anche il contesto del rilievo, che il dettaglio chiede insieme alla vulnerabilità.
	lead.do("GET", "/api/v1/problems/context?kind=finding&ref="+anyID[ordKey], nil, http.StatusOK)
	lead.do("GET", "/api/v1/problems/context?kind=finding&ref="+anyID[webKey], nil, http.StatusForbidden)
	lead.do("GET", V+"/dashboard", nil, http.StatusForbidden)
	excKeys := func(u *user) []string {
		var out []string
		for _, x := range list(u.do("GET", V+"/exceptions", nil, http.StatusOK)["items"]) {
			out = append(out, obj(x)["key"].(string))
		}
		slices.Sort(out)
		return out
	}
	if got := excKeys(lead); !slices.Equal(got, []string{"EV-2"}) {
		t.Fatalf("il referente di Ordini apre le eccezioni e i piani del suo team: %v", got)
	}
	lettore.do("GET", V+"/exceptions", nil, http.StatusForbidden)
	// Chi non è referente di nessun team non rivede nulla.
	if got := teamQueue(lettore); len(got) != 0 {
		t.Fatalf("coda di chi non è referente: %v", got)
	}
	if apps, _ := vulnsOf(lettore); len(apps) != 0 {
		t.Fatalf("chi non è referente non vede vulnerabilità: %v", apps)
	}
	lettore.do("GET", V+"/items/"+anyID[ordKey], nil, http.StatusNotFound)
	// Il referente di un altro team vede il suo, non questo; quando smette di esserlo smette di vedere.
	admin.do("PATCH", "/api/v1/teams/"+vetrina, map[string]any{"lead_id": lettore.member}, http.StatusNoContent)
	if got := teamQueue(lettore); !slices.Equal(got, []string{"EV-3"}) {
		t.Fatalf("coda del referente di Vetrina: %v", got)
	}
	if got := excKeys(lettore); !slices.Equal(got, []string{"EV-1", "EV-3"}) {
		t.Fatalf("il referente di Vetrina apre le eccezioni del suo team: %v", got)
	}
	if apps, _ := vulnsOf(lettore); apps[webKey] == 0 || len(apps) != 1 {
		t.Fatalf("il referente di Vetrina vede le vulnerabilità del suo team e solo quelle: %v", apps)
	}
	lettore.do("GET", V+"/items/"+anyID[webKey], nil, http.StatusOK)
	lettore.do("GET", V+"/items/"+anyID[ordKey], nil, http.StatusNotFound)
	if tl := obj(lettore.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"]); tl["leads_team"] != true {
		t.Fatalf("il referente ha la voce di menu delle vulnerabilità: %v", tl["leads_team"])
	}
	admin.do("PATCH", "/api/v1/teams/"+vetrina, map[string]any{"lead_id": dm.member}, http.StatusNoContent)
	if got := teamQueue(lettore); len(got) != 0 {
		t.Fatalf("tolto il ruolo di referente la coda è vuota: %v", got)
	}
	lettore.do("GET", V+"/items/"+anyID[webKey], nil, http.StatusNotFound)
	lettore.do("GET", V+"/exceptions", nil, http.StatusForbidden)
	if tl := obj(lettore.do("GET", "/api/v1/me", nil, http.StatusOK)["active_tenant"]); tl["leads_team"] == true {
		t.Fatalf("chi non è più referente non ha la voce di menu")
	}
	all, counts := queue(dm, "")
	if counts["eccezione"] != 1.0 || counts["piano_rimedio"] != 1.0 || counts["tappa"] != 2.0 || len(all) != 4 {
		t.Fatalf("coda unica: %s", jsonString(all))
	}
	if all[0]["key"] != "EV-2 · tappa 1" || all[0]["status"] != "da_fare" || all[0]["owner"] != "lead" {
		t.Fatalf("la prima scadenza è la prima tappa: %s", jsonString(all[0]))
	}
	for _, it := range all {
		if it["key"] == "EV-3" && (it["class_key"] != "eccezione_standard" || it["renewals"] != 1.0 || it["max_renewals"] != 1.0 || it["days_left"] != 51.0 ||
			!strings.Contains(jsonString(it["actions"]), "revoke")) {
			t.Fatalf("EV-3 nella coda: %s", jsonString(it))
		}
	}
	if l, _ := queue(dm, "?kind=tappa"); len(l) != 2 || !strings.Contains(jsonString(l[0]["actions"]), "step_done") {
		t.Fatalf("filtro per tipo: %v", l)
	}
	if l, _ := queue(dm, "?within=45"); len(l) != 1 || l[0]["key"] != "EV-2 · tappa 1" {
		t.Fatalf("filtro entro 45 giorni: %v", l)
	}
	if l, _ := queue(dm, "?body=investment_committee"); len(l) != 1 || l[0]["key"] != "EV-2" || l[0]["body"] != "Comitato rischi" {
		t.Fatalf("filtro per organo: %v", l)
	}
	if l, _ := queue(dm, "?status=in_ritardo"); len(l) != 0 {
		t.Fatalf("nessuna tappa in ritardo ancora: %v", l)
	}

	// --- Tappa in ritardo: un solo avviso al responsabile e il fatto sull'applicazione.
	setTime(day(62))
	runJob := func() devsecops.VulnReport {
		var rep devsecops.VulnReport
		if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
			var err error
			rep, err = dso.CheckVulnerabilitiesTenant(ctx, tx)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return rep
	}
	if rep := runJob(); rep.LateSteps != 1 {
		t.Fatalf("tappe in ritardo avvisate: %+v", rep)
	}
	if rep := runJob(); rep.LateSteps != 0 {
		t.Fatalf("l'avviso parte una volta sola: %+v", rep)
	}
	if err := d.Owner.QueryRow(ctx, `select count(*) from notifications where tenant_id = $1 and kind = 'vulnerability' and payload->>'event' = 'vuln_plan_step_late'`, ten.TenantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("notifica della tappa in ritardo: %d %v", n, err)
	}
	if r := admin.do("POST", "/api/v1/conditions/check", map[string]any{"condition": "tappe_in_ritardo: 1", "element": ordKey}, http.StatusOK); r["result"] != true {
		t.Fatalf("fatto tappe_in_ritardo: %v", r["facts"])
	}
	if l, _ := queue(lead, "?status=in_ritardo"); len(l) != 1 || l[0]["kind"] != "tappa" || l[0]["days_left"] != -2.0 {
		t.Fatalf("tappa in ritardo nella coda: %v", l)
	}
	// «Da fare» del responsabile della tappa.
	var waivers int
	for _, it := range list(lead.do("GET", "/api/v1/todo", nil, http.StatusOK)["deadlines"]) {
		if obj(it)["kind"] == "waiver" && obj(it)["key"] == "EV-2 · tappa 1" {
			waivers++
		}
	}
	if waivers != 1 {
		t.Fatalf("la tappa in ritardo non è in «Da fare» del responsabile")
	}
	var stepID string
	for _, x := range list(admin.do("GET", V+"/exceptions?status=approved", nil, http.StatusOK)["items"]) {
		if obj(x)["key"] == "EV-2" {
			stepID = obj(list(obj(x)["steps"])[0])["id"].(string)
		}
	}
	lettore.do("POST", V+"/plan-steps/"+stepID+"/done", map[string]any{"note": "x"}, http.StatusForbidden)
	done := lead.do("POST", V+"/plan-steps/"+stepID+"/done", map[string]any{"note": "Provato in collaudo"}, http.StatusOK)
	if s0 := obj(list(done["steps"])[0]); s0["done"] != true || s0["note"] != "Provato in collaudo" || s0["done_by"] != "lead" {
		t.Fatalf("tappa fatta: %s", jsonString(done["steps"]))
	}
	if r := admin.do("POST", "/api/v1/conditions/check", map[string]any{"condition": "tappe_in_ritardo: 0", "element": ordKey}, http.StatusOK); r["result"] != true {
		t.Fatalf("tappe in ritardo dopo la tappa fatta: %v", r["facts"])
	}
	// Il rinnovo di EV-3 è già stato usato (la classe ne ammette uno).
	renew(dm, ev3["id"].(string), day(100), http.StatusUnprocessableEntity)

	// --- Rinnovo del piano: porta le tappe non ancora fatte; il comitato lo decide di nuovo fuori seduta e torna da ratificare.
	setTime(day(280))
	var planID string
	for _, x := range list(admin.do("GET", V+"/exceptions?status=approved", nil, http.StatusOK)["items"]) {
		if obj(x)["key"] == "EV-2" {
			planID = obj(x)["id"].(string)
		}
	}
	ev4 := renew(dm, planID, day(500), http.StatusCreated)
	if ev4["key"] != "EV-4" || ev4["kind"] != "piano_rimedio" || ev4["renewal_of"] != "EV-2" || len(list(ev4["steps"])) != 1 {
		t.Fatalf("rinnovo del piano: %s", jsonString(ev4))
	}
	pres.do("POST", "/api/v1/approvals/steps/"+stepOf(pres, ordKey)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	if w := byCVE("CVE-2026-41002"); w["exception"] != "EV-4" || w["stage"] != "exception" {
		t.Fatalf("la vulnerabilità segue il piano rinnovato: %s", jsonString(w))
	}
	got = ratifyList(t, d, ten.TenantID, bodyID)
	if len(got) != 1 || got[0].Numbers[0] != "EV-4" {
		t.Fatalf("da ratificare dopo il rinnovo (EV-2 è già ratificata): %+v", got)
	}
	if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		return governance.RecordRatification(ctx, tx, engine.Actor{MemberID: pres.member}, meeting, got[0].ElementID, governance.Ratified, "")
	}); err != nil {
		t.Fatal(err)
	}
	if err := d.Owner.QueryRow(ctx, `select count(*) from approval_steps where tenant_id = $1 and ratification_outcome = 'ratified'`, ten.TenantID).Scan(&n); err != nil || n != 1 {
		t.Fatalf("passi ratificati: %d %v", n, err)
	}
	if got := ratifyList(t, d, ten.TenantID, bodyID); len(got) != 0 {
		t.Fatalf("niente più da ratificare: %v", got)
	}
}

func mustDay(s string) time.Time {
	x, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return x
}

func ratifyList(t *testing.T, d *db.DB, tenantID, bodyID string) []governance.RatifyItem {
	t.Helper()
	var out []governance.RatifyItem
	if err := d.InTenant(context.Background(), tenantID, db.TenantOpts{ReadOnly: true}, func(tx pgx.Tx) error {
		var err error
		out, err = governance.OffSessionToRatify(context.Background(), tx, bodyID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return out
}
