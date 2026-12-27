//go:build devtools

package itest

import (
	"bufio"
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
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// La scheda del software di terze parti: la versione che gira, gli aggiornamenti in attesa, quante
// vulnerabilità da correggere hanno una correzione a monte e dove stanno (prodotto, sistema
// dell'immagine, librerie). Senza il permesso di lettura è 403.
func TestDevsecopsThirdParties(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "tp-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	email := slug + "@" + slug + ".test"
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Terze parti", AdminEmail: email, AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "senza@" + slug + ".test", Name: "Senza", Password: testPassword}); err != nil {
		t.Fatal(err)
	}
	if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: "lettore@" + slug + ".test", Name: "Lettore", Password: testPassword, Roles: []string{"viewer"}}); err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Risk: risk.Register(eng, ap), Devsecops: devsecops.Register(eng, nil),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	work.Register(eng)
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, email, testPassword)
	senza := login(t, srv.URL, "senza@"+slug+".test", testPassword)
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	num := func(v any) int { f, _ := v.(float64); return int(f) }

	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;origine\nFRI;Frigate;di terze parti\n"}, http.StatusOK)
	var key string
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		if obj(a)["code"] == "FRI" {
			key = obj(a)["key"].(string)
		}
	}
	if key == "" {
		t.Fatal("applicazione non importata")
	}
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	push := func(path string, body map[string]any) {
		t.Helper()
		body["format"] = "regia.devsecops/v1"
		bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+path, body, http.StatusAccepted)
	}
	svc := map[string]any{"name": "frigate", "application": "FRI", "repository": "casa/infra"}
	at := time.Now().UTC().Add(-48 * time.Hour).Format(time.RFC3339)
	push("releases", map[string]any{"service": svc, "version": "0.14.0", "environment": "prod", "at": at})

	match := func(id, sev, pkg, typ, purl string, kev bool, fix string) map[string]any {
		v := map[string]any{"id": id, "severity": sev}
		if kev {
			v["knownExploited"] = []any{map[string]any{"cve": id}}
		}
		if fix != "" {
			v["fix"] = map[string]any{"state": "fixed", "versions": []string{fix}}
		}
		return map[string]any{"vulnerability": v, "artifact": map[string]any{"name": pkg, "version": "1.0.0", "type": typ, "purl": purl}}
	}
	push("vuln-reports", map[string]any{"service": svc, "version": "0.14.0", "scanned_at": time.Now().UTC().Format(time.RFC3339), "report": map[string]any{"matches": []any{
		match("CVE-2026-81001", "Critical", "frigate", "go-module", "pkg:github/blakeblackshear/frigate@0.14.0", true, ""),
		match("CVE-2026-81002", "High", "libssl3", "deb", "pkg:deb/debian/libssl3@3.0.1", false, "3.0.2"),
		match("CVE-2026-81003", "Critical", "libc6", "deb", "pkg:deb/debian/libc6@2.36", false, ""),
		match("CVE-2026-81004", "Critical", "numpy", "python", "pkg:pypi/numpy@1.20.0", false, "1.26.0"),
		match("CVE-2026-81005", "Medium", "zlib", "deb", "", false, ""),
		match("CVE-2026-81006", "High", "frigate", "go-module", "pkg:github/blakeblackshear/frigate@0.14.0", false, "0.14.1"),
	}}})
	push("dependency-updates", map[string]any{"service": svc, "engine": "renovate", "updates": []any{map[string]any{
		"ref": "renovate/frigate", "title": "Aggiorna frigate a 0.14.1", "state": "pending_approval", "update_type": "patch",
		"packages": []map[string]any{{"name": "ghcr.io/blakeblackshear/frigate", "from": "0.14.0", "to": "0.14.1"}}}}})

	const P = "/api/v1/devsecops/elements/"
	s := admin.do("GET", P+key+"/third-party", nil, http.StatusOK)

	// Senza la lettura delle vulnerabilità restano versioni e conteggi, non i pacchetti e i codici.
	reader := login(t, srv.URL, "lettore@"+slug+".test", testPassword)
	for _, path := range []string{P + key + "/third-party", "/api/v1/devsecops/overview"} {
		if r := reader.doRaw("GET", path, nil); r.status != http.StatusOK || strings.Contains(r.body, "CVE-2026-8100") || strings.Contains(r.body, "libssl3") {
			t.Fatalf("%s mostra le vulnerabilità a un lettore: %d %s", path, r.status, r.body)
		}
		if body := admin.doRaw("GET", path, nil).body; !strings.Contains(body, "CVE-2026-81001") {
			t.Fatalf("%s non mostra le vulnerabilità a chi le legge: %s", path, body)
		}
	}
	if part := reader.do("GET", P+key+"/third-party", nil, http.StatusOK); len(list(part["groups"])) == 0 || obj(list(part["groups"])[0])["packages"] == nil || num(obj(part["totals"])["critical"]) != 3 {
		t.Fatalf("la scheda di un lettore tiene i conteggi: %v", part)
	}

	svcs := list(s["services"])
	if len(svcs) != 1 || obj(svcs[0])["name"] != "frigate" {
		t.Fatalf("servizi: %v", s["services"])
	}
	run := list(obj(svcs[0])["running"])
	if len(run) != 1 || obj(run[0])["version"] != "0.14.0" || obj(run[0])["production"] != true || obj(svcs[0])["analyzed_at"] == nil {
		t.Fatalf("versione che gira e analisi: %v", svcs[0])
	}
	ups := list(s["updates"])
	if len(ups) != 1 || obj(ups[0])["state"] != "pending_approval" || len(list(obj(ups[0])["packages"])) != 1 || obj(list(obj(ups[0])["packages"])[0])["to"] != "0.14.1" {
		t.Fatalf("aggiornamenti: %v", s["updates"])
	}
	tot := obj(s["totals"])
	if num(tot["critical"]) != 3 || num(tot["high"]) != 2 || num(tot["medium"]) != 1 || num(tot["low"]) != 0 || num(tot["kev"]) != 1 {
		t.Fatalf("totali: %v", tot)
	}
	fix := obj(s["fix"])
	with, without := obj(fix["with_fix"]), obj(fix["without_fix"])
	if num(with["critical"]) != 1 || num(with["high"]) != 2 || num(with["other"]) != 0 ||
		num(without["critical"]) != 2 || num(without["high"]) != 0 || num(without["other"]) != 1 {
		t.Fatalf("correzioni a monte: %v", fix)
	}
	groups := map[string]map[string]any{}
	for _, g := range list(s["groups"]) {
		m := obj(g)
		k := m["key"].(string)
		if st, _ := m["subtype"].(string); st != "" {
			k += ":" + st
		}
		groups[k] = m
	}
	want := map[string][6]int{ // critiche, alte, altre, kev, con correzione, pacchetti
		"product":        {1, 1, 0, 1, 1, 1},
		"os":             {1, 1, 1, 0, 1, 3},
		"libraries:pypi": {1, 0, 0, 0, 1, 1},
	}
	if len(groups) != len(want) {
		t.Fatalf("gruppi: %v", s["groups"])
	}
	for k, w := range want {
		g := groups[k]
		got := [6]int{num(g["critical"]), num(g["high"]), num(g["other"]), num(g["kev"]), num(g["with_fix"]), len(list(g["packages"]))}
		if g == nil || got != w || num(g["more"]) != 0 {
			t.Fatalf("gruppo %s: %v (atteso %v)", k, g, w)
		}
	}
	if first := obj(list(groups["product"]["packages"])[0]); first["name"] != "frigate" || num(first["kev"]) != 1 || num(first["count"]) != 2 {
		t.Fatalf("pacchetti del prodotto: %v", groups["product"]["packages"])
	}
	// Da guardare per prime: la sfruttata e la alta del prodotto stesso; non le altre.
	hl := list(s["highlights"])
	if len(hl) != 2 || obj(hl[0])["cve"] != "CVE-2026-81001" || obj(hl[0])["kev"] != true || obj(hl[1])["cve"] != "CVE-2026-81006" || obj(hl[1])["id"] == "" {
		t.Fatalf("da guardare per prime: %v", hl)
	}

	// Senza confronto l'aggiornamento non ha impatto.
	if obj(ups[0])["impact"] != nil {
		t.Fatalf("impatto non atteso: %v", ups[0])
	}
	// Un aggiornamento con il confronto dell'immagine proposta: lo si legge nella scheda.
	upd := map[string]any{"ref": "renovate/frigate", "title": "Aggiorna frigate a 0.14.1", "state": "pending_approval", "update_type": "patch",
		"packages": []map[string]any{{"name": "ghcr.io/blakeblackshear/frigate", "from": "0.14.0", "to": "0.14.1"}},
		"impact": map[string]any{"closes": map[string]any{"critical": 8, "high": 40, "other": 72}, "adds": map[string]any{"other": 3},
			"remains": map[string]any{"critical": 2, "high": 9, "other": 599}, "target": "ghcr.io/blakeblackshear/frigate:0.14.1"}}
	push("dependency-updates", map[string]any{"service": svc, "engine": "renovate", "updates": []any{upd}})
	im := obj(obj(list(admin.do("GET", P+key+"/third-party", nil, http.StatusOK)["updates"])[0])["impact"])
	if im == nil || num(obj(im["closes"])["critical"]) != 8 || num(obj(im["closes"])["high"]) != 40 || num(obj(im["adds"])["other"]) != 3 ||
		num(obj(im["remains"])["other"]) != 599 || im["target"] != "ghcr.io/blakeblackshear/frigate:0.14.1" || im["analyzed_at"] == nil || im["analyzed_at"] == "" {
		t.Fatalf("impatto: %v", im)
	}
	// Numeri negativi o assurdi: errore di validazione.
	upd["impact"] = map[string]any{"closes": map[string]any{"critical": -1}}
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/dependency-updates", map[string]any{"format": "regia.devsecops/v1", "service": svc, "engine": "renovate",
		"updates": []any{upd}}, http.StatusUnprocessableEntity)
	// L'elenco è autorevole: un invio senza impatto lo toglie.
	delete(upd, "impact")
	push("dependency-updates", map[string]any{"service": svc, "engine": "renovate", "updates": []any{upd}})
	if after := obj(list(admin.do("GET", P+key+"/third-party", nil, http.StatusOK)["updates"])[0]); after["impact"] != nil {
		t.Fatalf("impatto rimasto: %v", after)
	}

	// Lo stesso prodotto su un'altra macchina, arrivato come un'altra applicazione: si riuniscono in una.
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;origine\nFR2;Frigate garage;di terze parti\nNOI;Nostra;sviluppata da noi\n"}, http.StatusOK)
	keys := map[string]string{}
	apps := func(code string) map[string]any {
		for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
			keys[obj(a)["code"].(string)] = obj(a)["key"].(string)
		}
		for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
			if obj(a)["code"] == code {
				return obj(a)
			}
		}
		return nil
	}
	apps("")
	svc2 := map[string]any{"name": "frigate-garage", "application": "FR2", "repository": "casa/infra"}
	push("deployments", map[string]any{"service": svc2, "version": "0.13.0", "environment": "prod", "status": "succeeded", "at": at})
	push("vuln-reports", map[string]any{"service": svc2, "version": "0.13.0", "scanned_at": time.Now().UTC().Format(time.RFC3339), "report": map[string]any{"matches": []any{
		match("CVE-2026-81001", "Critical", "frigate", "go-module", "pkg:github/blakeblackshear/frigate@0.14.0", true, ""),
		match("CVE-2026-81009", "High", "libssl3", "deb", "pkg:deb/debian/libssl3@3.0.1", false, ""),
	}}})
	until := time.Now().UTC().AddDate(0, 1, 0).Format("2006-01-02")
	admin.do("POST", "/api/v1/devsecops/vuln/statements", map[string]any{"cve": "CVE-2026-81009", "application": keys["FR2"], "status": "not_affected",
		"justification": "component_not_present", "note": "Non c'è", "until": until}, http.StatusCreated)
	join := func(c *user, want int, body map[string]any) map[string]any {
		t.Helper()
		return c.do("POST", P+key+"/join", body, want)
	}
	join(senza, http.StatusForbidden, map[string]any{"applications": []string{keys["FR2"]}})
	join(admin, http.StatusUnprocessableEntity, map[string]any{"applications": []string{keys["NOI"]}})
	join(admin, http.StatusUnprocessableEntity, map[string]any{"applications": []string{key}})
	join(admin, http.StatusUnprocessableEntity, map[string]any{"applications": []string{}})
	// L'anteprima non cambia nulla, e non si annuncia alle pagine aperte: la pagina che la mostra si ricaricherebbe,
	// la richiederebbe di nuovo e così all'infinito. La riunione vera invece si annuncia.
	evCtx, evStop := context.WithCancel(ctx)
	defer evStop()
	evReq, _ := http.NewRequestWithContext(evCtx, "GET", srv.URL+"/api/v1/events", nil)
	evResp, err := admin.c.Do(evReq)
	if err != nil || evResp.StatusCode != http.StatusOK {
		t.Fatalf("flusso di eventi: %v %v", err, evResp)
	}
	events := make(chan string, 32)
	go func() {
		defer evResp.Body.Close()
		for sc := bufio.NewScanner(evResp.Body); sc.Scan(); {
			if s, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
				events <- s
			}
		}
	}()
	announced := func(wait time.Duration) string {
		select {
		case s := <-events:
			return s
		case <-time.After(wait):
			return ""
		}
	}
	prev := join(admin, http.StatusOK, map[string]any{"applications": []string{keys["FR2"]}, "dry_run": true})
	if ev := announced(700 * time.Millisecond); ev != "" {
		t.Fatalf("l'anteprima della riunione non è una modifica da annunciare, arrivato %s", ev)
	}
	if a := obj(list(prev["applications"])[0]); len(list(a["services"])) != 1 || num(prev["statements_lost"]) != 1 || num(prev["statements_gained"]) != 0 {
		t.Fatalf("anteprima: %v", prev)
	}
	if n := len(list(admin.do("GET", P+key+"/third-party", nil, http.StatusOK)["services"])); n != 1 {
		t.Fatalf("l'anteprima ha spostato i servizi: %d", n)
	}
	join(admin, http.StatusOK, map[string]any{"applications": []string{keys["FR2"]}})
	if ev := announced(3 * time.Second); !strings.Contains(ev, "/join") {
		t.Fatalf("la riunione si annuncia alle pagine aperte, arrivato %q", ev)
	}
	s = admin.do("GET", P+key+"/third-party", nil, http.StatusOK)
	tot = obj(s["totals"])
	// 5 gravi e 1 media di prima, più la sfruttata e la alta (la dichiarazione era dell'altra applicazione) del garage.
	if len(list(s["services"])) != 2 || num(tot["critical"]) != 4 || num(tot["high"]) != 3 || num(tot["kev"]) != 2 {
		t.Fatalf("dopo l'unione: servizi %v, totali %v", s["services"], tot)
	}
	// La stessa CVE su due installazioni è una riga sola, con i due servizi.
	if hl = list(s["highlights"]); len(hl) != 2 || len(list(obj(hl[0])["services"])) != 2 {
		t.Fatalf("da guardare per prime dopo l'unione: %v", hl)
	}
	if n := len(list(admin.do("GET", P+key+"/installations", nil, http.StatusOK)["items"])); n != 2 {
		t.Fatalf("installazioni dopo l'unione: %d", n)
	}
	if a := apps("FR2"); a["joined_into"] != key || a["joined_into_title"] != "Frigate" {
		t.Fatalf("l'applicazione rimasta vuota: %v", a)
	}
	// La pipeline continua a dichiarare l'applicazione di prima: vince chi l'ha riunita.
	push("deployments", map[string]any{"service": svc2, "version": "0.14.0", "environment": "prod", "status": "succeeded"})
	if n := len(list(admin.do("GET", P+key+"/third-party", nil, http.StatusOK)["services"])); n != 2 {
		t.Fatalf("l'invio successivo ha separato i servizi: %d", n)
	}

	// Si torna indietro riassociando il servizio: l'applicazione riunita torna in esercizio.
	for _, sv := range list(admin.do("GET", P+key+"/third-party", nil, http.StatusOK)["services"]) {
		if obj(sv)["name"] == "frigate-garage" {
			admin.do("PATCH", "/api/v1/devsecops/services/"+obj(sv)["id"].(string), map[string]any{"application": "FR2"}, http.StatusOK)
		}
	}
	if a := apps("FR2"); a["joined_into"] != nil {
		t.Fatalf("dopo il ripristino: %v", a)
	}

	// Chi non ha il permesso di lettura riceve 403.
	senza.do("GET", P+key+"/third-party", nil, http.StatusForbidden)
}
