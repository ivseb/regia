//go:build devtools

package itest

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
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
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// DevSecOps: vedere e smistare. KEV ed EPSS dai report di grype; la vista per CVE;
// il triage riusabile (dichiarazioni VEX) con chi può dichiarare dove, la dichiarazione più
// specifica che vince, i finding futuri che la seguono, la revoca e la scadenza che li rimettono
// da correggere; la coda delle applicazioni senza padrone; l'orologio per fase.
func TestDevsecopsTriage(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "tri-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Triage", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision})
	if err != nil {
		t.Fatal(err)
	}
	add := func(name string, roles ...string) {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name, Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	add("lead", "editor")
	add("lettore", "viewer")

	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	work.Register(eng)
	rk := risk.Register(eng, ap)
	dso := devsecops.Register(eng, nil)
	var clock atomic.Int64
	setTime := func(t time.Time) { clock.Store(t.Unix()) }
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	setTime(base)
	now := func() time.Time { return time.Unix(clock.Load(), 0).UTC() }
	dso.Now, rk.Now = now, now
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Risk: rk, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, lead, lettore := u("admin"), u("lead"), u("lettore")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }
	day := func(n int) string { return now().AddDate(0, 0, n).Format(time.DateOnly) }
	const V = "/api/v1/devsecops/vuln"

	// --- Catalogo: ORD del team Ordini (referente `lead`), WEB del team Vetrina, LEG senza team.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Ordini", "lead_id": lead.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Vetrina"}, http.StatusCreated)
	csv := "codice;nome;criticita;funzione_critica;classificazione_dati;team;asset\n" +
		"ORD;Gestione ordini;alta;no;personali;Ordini;Commercio elettronico\n" +
		"WEB;Vetrina web;media;no;pubblici;Vetrina;Commercio elettronico\n" +
		"LEG;Gestionale storico;media;no;pubblici;;Commercio elettronico\n"
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": csv}, http.StatusOK)
	keys := map[string]string{}
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		keys[obj(a)["code"].(string)] = obj(a)["key"].(string)
	}
	if len(keys) != 3 {
		t.Fatalf("applicazioni importate: %v", keys)
	}

	pipeTok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, pipeTok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	svc := func(name, app string) map[string]any {
		return map[string]any{"name": name, "repository": "shop/" + name, "application": app}
	}
	orders, web, legacy := svc("orders-api", "ORD"), svc("shop-web", "WEB"), svc("legacy", "LEG")
	for _, s := range []map[string]any{orders, web, legacy} {
		push("releases", map[string]any{"service": s, "version": "1.0.0", "environment": "prod", "at": "2026-11-30T09:00:00Z"})
	}
	// grype dalla 0.80 aggiunge il catalogo KEV e l'EPSS a ogni vulnerabilità.
	match := func(id, sev, pkg string, kev bool, epss float64) map[string]any {
		v := map[string]any{"id": id, "severity": sev}
		if kev {
			v["knownExploited"] = []any{map[string]any{"cve": id, "knownRansomwareCampaignUse": "Unknown"}}
		}
		if epss > 0 {
			v["epss"] = []any{map[string]any{"cve": id, "epss": epss, "percentile": 0.99}}
		}
		return map[string]any{"vulnerability": v, "artifact": map[string]any{"name": pkg, "version": "1.0.0", "type": "npm", "purl": "pkg:npm/" + pkg + "@1.0.0"}}
	}
	report := func(s map[string]any, at string, matches ...any) {
		push("vuln-reports", map[string]any{"service": s, "version": "1.0.0", "scanned_at": at, "report": map[string]any{"matches": matches}})
	}
	const cveA, cveB, cveC = "CVE-2026-40001", "CVE-2026-40002", "CVE-2026-40003"
	report(orders, "2026-12-01T08:00:00Z", match(cveA, "Critical", "lodash", true, 0.91), match(cveB, "High", "express", false, 0.02))
	report(web, "2026-12-01T08:00:00Z", match(cveA, "Critical", "lodash", true, 0.91))
	report(legacy, "2026-12-01T08:00:00Z", match(cveC, "Medium", "moment", false, 0))

	finding := func(cve, app string) map[string]any {
		t.Helper()
		for _, x := range list(admin.do("GET", V+"/items?stage=all&cve="+cve, nil, http.StatusOK)["items"]) {
			if obj(x)["application_key"] == keys[app] {
				return obj(x)
			}
		}
		t.Fatalf("%s su %s non trovata", cve, app)
		return nil
	}
	if a := finding(cveA, "ORD"); a["kev"] != true || a["epss"].(float64) < 0.9 || a["statement"] != nil {
		t.Fatalf("KEV ed EPSS dal report di grype: %s", jsonString(a))
	}
	if b := finding(cveB, "ORD"); b["kev"] != false {
		t.Fatalf("non sfruttata: %s", jsonString(b))
	}
	if n := len(list(admin.do("GET", V+"/items?kev=1", nil, http.StatusOK)["items"])); n != 2 {
		t.Fatalf("filtro «sfruttate»: %d", n)
	}

	// --- Cruscotto: due sfruttate, una senza padrone (LEG), quattro senza triage.
	dash := admin.do("GET", V+"/dashboard", nil, http.StatusOK)
	k := obj(dash["kpis"])
	if num(k["kev_open"]) != 2 || num(k["ownerless"]) != 1 || num(k["untriaged"]) != 4 || num(k["not_affected"]) != 0 {
		t.Fatalf("numeri del cruscotto: %s", jsonString(k))
	}
	if o := list(dash["ownerless"]); len(o) != 1 || obj(o[0])["key"] != keys["LEG"] || num(obj(o[0])["open"]) != 1 {
		t.Fatalf("coda senza padrone: %s", jsonString(dash["ownerless"]))
	}

	// --- Vista per CVE: prima la sfruttata, su due applicazioni.
	cves := list(admin.do("GET", V+"/cves", nil, http.StatusOK)["items"])
	if len(cves) != 3 || obj(cves[0])["cve"] != cveA || num(obj(cves[0])["applications"]) != 2 || obj(cves[0])["kev"] != true ||
		obj(cves[0])["triage"] != "none" || obj(cves[0])["severity"] != "critical" {
		t.Fatalf("vista per CVE: %s", jsonString(cves))
	}
	// La vista per CVE è di chi legge le vulnerabilità: il Lettore no (lettura per modulo).
	lettore.do("GET", V+"/cves?application="+keys["LEG"], nil, http.StatusForbidden)
	if l := list(lead.do("GET", V+"/cves?application="+keys["LEG"], nil, http.StatusOK)["items"]); len(l) != 1 || obj(l[0])["cve"] != cveC {
		t.Fatalf("vista per CVE filtrata: %s", jsonString(l))
	}
	det := lead.do("GET", V+"/cves/"+strings.ToLower(cveA), nil, http.StatusOK)
	if len(list(det["items"])) != 2 || det["can_declare_all"] != false || len(list(det["declarable_applications"])) != 1 ||
		obj(list(det["declarable_applications"])[0])["key"] != keys["ORD"] {
		t.Fatalf("dettaglio della CVE per il referente: %s", jsonString(det))
	}
	admin.do("GET", V+"/cves/CVE-2000-0001", nil, http.StatusNotFound)

	// --- Chi dichiara: il lettore no; il referente solo per le applicazioni del suo team.
	stmt := func(u *user, body map[string]any, want int) map[string]any {
		t.Helper()
		return u.do("POST", V+"/statements", body, want)
	}
	na := func(app string) map[string]any {
		b := map[string]any{"cve": cveA, "status": "not_affected", "justification": "vulnerable_code_not_in_execute_path",
			"note": "La funzione vulnerabile (template) non è usata", "until": day(90)}
		if app != "" {
			b["application"] = keys[app]
		}
		return b
	}
	stmt(lettore, na("ORD"), http.StatusForbidden)
	if r := stmt(lead, na(""), http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.vex_security_only" {
		t.Fatalf("il referente dichiara per tutte: %s", jsonString(r))
	}
	if r := stmt(lead, na("WEB"), http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.vex_not_lead" {
		t.Fatalf("il referente dichiara per un altro team: %s", jsonString(r))
	}
	bad := func(change map[string]any, code string) {
		t.Helper()
		b := na("ORD")
		for k, v := range change {
			if v == nil {
				delete(b, k)
			} else {
				b[k] = v
			}
		}
		r := stmt(lead, b, http.StatusUnprocessableEntity)
		if code != "" && r["code"] != code {
			t.Fatalf("validazione %v: %s", change, jsonString(r))
		}
	}
	bad(map[string]any{"until": day(400)}, "validation.devsecops.vex_too_long")
	bad(map[string]any{"until": day(0)}, "validation.devsecops.vex_until_past")
	bad(map[string]any{"cve": "CVE 2026"}, "validation.devsecops.vex_cve")
	bad(map[string]any{"justification": nil}, "")
	bad(map[string]any{"note": " "}, "")
	bad(map[string]any{"status": "boh"}, "")

	// --- Il referente: «non ci riguarda» su ORD. Esce dal lavoro da fare; WEB no.
	r := stmt(lead, na("ORD"), http.StatusCreated)
	leadStmt := obj(r["statement"])
	if num(r["applied"]) != 1 || leadStmt["code"] != "VEX-1" || leadStmt["state"] != "active" || num(leadStmt["findings"]) != 1 || leadStmt["can_revoke"] != true {
		t.Fatalf("dichiarazione del referente: %s", jsonString(r))
	}
	if a := finding(cveA, "ORD"); a["stage"] != "not_affected" || a["statement"] != "VEX-1" || a["statement_status"] != "not_affected" {
		t.Fatalf("ORD dopo il triage: %s", jsonString(a))
	}
	if a := finding(cveA, "WEB"); a["stage"] != "open" {
		t.Fatalf("WEB non è toccata: %s", jsonString(a))
	}
	if r := stmt(lead, na("ORD"), http.StatusUnprocessableEntity); r["code"] != "validation.devsecops.vex_duplicate" {
		t.Fatalf("doppione: %s", jsonString(r))
	}
	if c := obj(list(admin.do("GET", V+"/cves?q="+cveA, nil, http.StatusOK)["items"])[0]); c["triage"] != "partial" || num(c["not_affected"]) != 1 || num(c["open"]) != 1 {
		t.Fatalf("CVE con triage parziale: %s", jsonString(c))
	}

	// --- Sicurezza: «non ci riguarda» per tutte le applicazioni. Vale anche per i finding che
	// arriveranno (LEG la rileva dopo); su ORD resta quella del referente, più specifica.
	r = stmt(admin, na(""), http.StatusCreated)
	allStmt := obj(r["statement"])
	if num(r["applied"]) != 1 || allStmt["code"] != "VEX-2" {
		t.Fatalf("dichiarazione per tutte: %s", jsonString(r))
	}
	if a := finding(cveA, "ORD"); a["statement"] != "VEX-1" {
		t.Fatalf("la più specifica vince: %s", jsonString(a))
	}
	setTime(base.Add(time.Hour))
	report(legacy, "2026-12-01T10:00:00Z", match(cveC, "Medium", "moment", false, 0), match(cveA, "Critical", "lodash", true, 0.91))
	if a := finding(cveA, "LEG"); a["stage"] != "not_affected" || a["statement"] != "VEX-2" {
		t.Fatalf("un finding nuovo segue il triage già scritto: %s", jsonString(a))
	}
	if c := obj(list(admin.do("GET", V+"/cves?q="+cveA, nil, http.StatusOK)["items"])[0]); c["triage"] != "not_affected" || num(c["open"]) != 0 || num(c["not_affected"]) != 3 {
		t.Fatalf("CVE tutta coperta: %s", jsonString(c))
	}
	// Una nuova scansione della vetrina non la riapre.
	report(web, "2026-12-01T10:30:00Z", match(cveA, "Critical", "lodash", true, 0.93))
	if a := finding(cveA, "WEB"); a["stage"] != "not_affected" || a["epss"].(float64) < 0.92 {
		t.Fatalf("WEB dopo una nuova scansione: %s", jsonString(a))
	}

	// --- «Ci riguarda»: il triage è fatto, lo stadio non cambia.
	r = stmt(admin, map[string]any{"cve": cveB, "status": "affected", "justification": "component_not_present", "note": "Raggiungibile dall'API pubblica", "until": day(30)}, http.StatusCreated)
	if num(r["applied"]) != 0 || obj(r["statement"])["justification"] != nil {
		t.Fatalf("«ci riguarda»: %s", jsonString(r))
	}
	if b := finding(cveB, "ORD"); b["stage"] != "open" || b["statement"] != "VEX-3" || b["statement_status"] != "affected" {
		t.Fatalf("ORD dopo «ci riguarda»: %s", jsonString(b))
	}
	if k := obj(admin.do("GET", V+"/dashboard", nil, http.StatusOK)["kpis"]); num(k["untriaged"]) != 1 || num(k["not_affected"]) != 3 || num(k["kev_open"]) != 0 {
		t.Fatalf("numeri dopo il triage: %s", jsonString(k))
	}

	// --- Revoca: senza nota no; il referente non revoca quella di sicurezza; WEB e LEG tornano
	// da correggere, ORD resta con quella del referente.
	admin.do("POST", V+"/statements/"+allStmt["id"].(string)+"/revoke", map[string]any{"note": ""}, http.StatusUnprocessableEntity)
	lead.do("POST", V+"/statements/"+allStmt["id"].(string)+"/revoke", map[string]any{"note": "no"}, http.StatusUnprocessableEntity)
	r = admin.do("POST", V+"/statements/"+allStmt["id"].(string)+"/revoke", map[string]any{"note": "Il template ora è usato dal nuovo modulo"}, http.StatusOK)
	if num(r["ended"]) != 2 || obj(r["statement"])["state"] != "revoked" || obj(r["statement"])["can_revoke"] != false {
		t.Fatalf("revoca: %s", jsonString(r))
	}
	admin.do("POST", V+"/statements/"+allStmt["id"].(string)+"/revoke", map[string]any{"note": "di nuovo"}, http.StatusUnprocessableEntity)
	if a := finding(cveA, "WEB"); a["stage"] != "open" || a["statement"] != nil {
		t.Fatalf("WEB dopo la revoca: %s", jsonString(a))
	}
	if a := finding(cveA, "ORD"); a["stage"] != "not_affected" {
		t.Fatalf("ORD dopo la revoca di quella generale: %s", jsonString(a))
	}
	wid := finding(cveA, "WEB")["id"].(string)
	var kinds []string
	for _, e := range list(admin.do("GET", V+"/items/"+wid, nil, http.StatusOK)["events"]) {
		kinds = append(kinds, obj(e)["kind"].(string))
	}
	if strings.Join(kinds, ",") != "vex_ended,vex" {
		t.Fatalf("registro della vetrina: %v", kinds)
	}
	sts := list(admin.do("GET", V+"/statements?cve="+cveA, nil, http.StatusOK)["items"])
	if len(sts) != 2 || len(list(admin.do("GET", V+"/statements?state=revoked", nil, http.StatusOK)["items"])) != 1 {
		t.Fatalf("elenco delle dichiarazioni: %s", jsonString(sts))
	}

	// --- Orologio per fase: CVE-B su ORD, scoperta alle 8, presa in carico 3 ore dopo, risolta
	// dopo altre 8, sparita dalla produzione 20 ore dopo.
	bid := finding(cveB, "ORD")["id"].(string)
	setTime(base.Add(2 * time.Hour))
	lead.do("POST", V+"/bulk", map[string]any{"ids": []string{bid}, "action": "take"}, http.StatusOK)
	setTime(base.Add(10 * time.Hour))
	lead.do("POST", V+"/bulk", map[string]any{"ids": []string{bid}, "action": "resolve"}, http.StatusOK)
	ph := obj(admin.do("GET", V+"/items/"+bid, nil, http.StatusOK)["phases"])
	if ph["current"] != "release" || ph["triage_hours"].(float64) != 3 || ph["fix_hours"].(float64) != 8 {
		t.Fatalf("fasi dopo «risolta»: %s", jsonString(ph))
	}
	setTime(base.Add(30 * time.Hour))
	report(orders, "2026-12-02T15:00:00Z", match(cveA, "Critical", "lodash", true, 0.91))
	ph = obj(admin.do("GET", V+"/items/"+bid, nil, http.StatusOK)["phases"])
	if ph["current"] != "done" || ph["release_hours"].(float64) != 20 || ph["approval_hours"].(float64) != 0 {
		t.Fatalf("fasi dopo la chiusura: %s", jsonString(ph))
	}
	if ph := obj(admin.do("GET", V+"/items/"+wid, nil, http.StatusOK)["phases"]); ph["current"] != "fix" {
		t.Fatalf("fase della vetrina: %s", jsonString(ph))
	}
	dash = admin.do("GET", V+"/dashboard", nil, http.StatusOK)
	if p := obj(dash["phases"]); num(p["count"]) != 1 || p["fix_hours"].(float64) != 8 || p["approval_hours"] != nil || num(dash["phase_days"]) != 90 {
		t.Fatalf("mediane per fase: %s", jsonString(p))
	}
	if pt := list(dash["phase_teams"]); len(pt) != 1 || obj(pt[0])["name"] != "Ordini" {
		t.Fatalf("mediane per team: %s", jsonString(pt))
	}

	// --- Scadenza: tra 91 giorni la dichiarazione del referente non vale più e ORD torna da
	// correggere con il giro periodico.
	setTime(base.AddDate(0, 0, 91))
	var rep devsecops.VulnReport
	if err := d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, func(tx pgx.Tx) error {
		var err error
		rep, err = dso.CheckVulnerabilitiesTenant(ctx, tx)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if rep.StatementsEnded != 1 {
		t.Fatalf("triage scaduti: %+v", rep)
	}
	if a := finding(cveA, "ORD"); a["stage"] != "open" || a["statement"] != nil {
		t.Fatalf("ORD dopo la scadenza: %s", jsonString(a))
	}
	// Scadute: quella del referente e «ci riguarda» su CVE-B (30 giorni); la seconda non segue
	// più nessun finding da correggere (CVE-B è chiusa).
	exp := list(admin.do("GET", V+"/statements?state=expired", nil, http.StatusOK)["items"])
	if len(exp) != 2 || obj(exp[1])["code"] != "VEX-1" || obj(exp[1])["can_revoke"] != false || num(obj(exp[1])["findings"]) != 0 || num(obj(exp[0])["findings"]) != 0 {
		t.Fatalf("dichiarazioni scadute: %s", jsonString(exp))
	}

	// --- Registro.
	var audits int
	if err := d.Owner.QueryRow(ctx, `select count(*) from audit_log where tenant_id = $1 and action in ('devsecops.vex_create', 'devsecops.vex_revoke')`, ten.TenantID).Scan(&audits); err != nil || audits != 4 {
		t.Fatalf("registro: %d %v", audits, err)
	}
}
