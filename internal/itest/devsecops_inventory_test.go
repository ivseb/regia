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

// L'inventario dichiarato tiene allineati i servizi di una fonte: quelli nuovi compaiono, quelli non più
// dichiarati si archiviano da soli, quelli che tornano si ripristinano. Non tocca i servizi di altre fonti
// né quelli archiviati a mano, e un elenco vuoto si rifiuta.
func TestDevsecopsDeclaredInventory(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "inv-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	email := slug + "@" + slug + ".test"
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Inventario", AdminEmail: email, AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}}); err != nil {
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
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)

	stato := func() map[string]bool { // nome -> archiviato
		out := map[string]bool{}
		l, _ := admin.do("GET", "/api/v1/devsecops/config", nil, http.StatusOK)["services"].([]any)
		for _, it := range l {
			m := it.(map[string]any)
			out[m["name"].(string)] = m["archived_at"] != nil
		}
		return out
	}
	invia := func(want int, nomi ...string) map[string]any {
		t.Helper()
		servizi := []any{}
		for _, n := range nomi {
			servizi = append(servizi, map[string]any{"name": n, "repository": "casa/infra"})
		}
		return bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/service-inventories",
			map[string]any{"format": "regia.devsecops/v1", "source": "casa-infra", "services": servizi}, want)
	}
	nomi := func(v any) string {
		l, _ := v.([]any)
		s := []string{}
		for _, x := range l {
			s = append(s, x.(string))
		}
		return strings.Join(s, ",")
	}

	// Un servizio di un'altra provenienza: l'inventario non lo deve toccare.
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/services", map[string]any{"format": "regia.devsecops/v1", "name": "mio-codice", "repository": "io/mio-codice"}, http.StatusAccepted)

	r := invia(http.StatusOK, "casa-gitea", "casa-monitoring", "casa-traefik")
	if nomi(r["created"]) != "casa-gitea,casa-monitoring,casa-traefik" || nomi(r["archived"]) != "" {
		t.Fatalf("primo invio: %v", r)
	}

	// Tolto il monitoraggio, aggiunta un'app nuova.
	r = invia(http.StatusOK, "casa-gitea", "casa-traefik", "casa-jellyfin")
	if nomi(r["created"]) != "casa-jellyfin" || nomi(r["archived"]) != "casa-monitoring" {
		t.Fatalf("secondo invio: %v", r)
	}
	if s := stato(); !s["casa-monitoring"] || s["casa-gitea"] || s["casa-jellyfin"] || s["mio-codice"] {
		t.Fatalf("stato dopo il secondo invio: %v", s)
	}

	// Il monitoraggio torna: l'inventario ripristina ciò che aveva archiviato lui.
	r = invia(http.StatusOK, "casa-gitea", "casa-traefik", "casa-jellyfin", "casa-monitoring")
	if nomi(r["restored"]) != "casa-monitoring" || stato()["casa-monitoring"] {
		t.Fatalf("ritorno: %v %v", r, stato())
	}

	// Un servizio archiviato a mano resta archiviato anche se è ancora dichiarato.
	var id string
	l, _ := admin.do("GET", "/api/v1/devsecops/config", nil, http.StatusOK)["services"].([]any)
	for _, it := range l {
		if m := it.(map[string]any); m["name"] == "casa-traefik" {
			id = m["id"].(string)
		}
	}
	admin.do("PATCH", "/api/v1/devsecops/services/"+id, map[string]any{"archived": true, "note": "non mi interessa"}, http.StatusOK)
	r = invia(http.StatusOK, "casa-gitea", "casa-traefik", "casa-jellyfin", "casa-monitoring")
	if nomi(r["restored"]) != "" || !stato()["casa-traefik"] {
		t.Fatalf("archiviato a mano: %v %v", r, stato())
	}

	// Un elenco vuoto non archivia tutto: si rifiuta.
	invia(http.StatusUnprocessableEntity)
	if s := stato(); s["casa-gitea"] || s["casa-jellyfin"] || s["casa-monitoring"] {
		t.Fatalf("l'elenco vuoto ha archiviato qualcosa: %v", s)
	}
}

// Con create_applications ogni servizio dell'inventario diventa un'applicazione di terze parti del catalogo:
// non si duplica a un secondo invio, si ritira quando l'ultimo servizio sparisce e torna in esercizio col
// servizio; un'applicazione preesistente (stesso codice) non cambia origine né si ritira mai, e un'associazione
// fatta a mano non si scavalca. Le viste filtrano per origine.
func TestDevsecopsApplicationInventory(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "invapp-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	email := slug + "@" + slug + ".test"
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Inventario applicazioni", AdminEmail: email, AdminPassword: testPassword,
		Provision: []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}})
	if err != nil {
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
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "CI", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	list := func(v any) []any { l, _ := v.([]any); return l }
	nomi := func(v any) string {
		s := []string{}
		for _, x := range list(v) {
			s = append(s, x.(string))
		}
		return strings.Join(s, ",")
	}

	// Il token della pipeline non crea applicazioni per le vie del catalogo: solo attraverso l'inventario.
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/architecture/applications", map[string]any{"name": "Abusiva"}, http.StatusForbidden)

	// Un'applicazione nostra (l'importazione legge anche la colonna «origine») e una già dichiarata di terze parti.
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice;nome;origine\nPRE;Preesistente;\nESTERNA;Esterna;di terze parti\n"}, http.StatusOK)
	origine := func(codice string) string {
		var o string
		if err := d.Owner.QueryRow(ctx, "select origin from ext_application where tenant_id = $1 and lower(code) = lower($2)", ten.TenantID, codice).Scan(&o); err != nil {
			t.Fatalf("origine di %s: %v", codice, err)
		}
		return o
	}
	ciclo := func(codice string) string {
		var o *string
		if err := d.Owner.QueryRow(ctx, "select lifecycle from ext_application where tenant_id = $1 and lower(code) = lower($2)", ten.TenantID, codice).Scan(&o); err != nil {
			t.Fatalf("ciclo di vita di %s: %v", codice, err)
		}
		if o == nil {
			return ""
		}
		return *o
	}
	if origine("PRE") != "internal" || origine("ESTERNA") != "third_party" {
		t.Fatalf("origini dell'importazione: %s %s", origine("PRE"), origine("ESTERNA"))
	}
	appsDi := func(servizio string) string { // titolo dell'applicazione del servizio
		var titolo *string
		if err := d.Owner.QueryRow(ctx, `select e.title from services sv left join elements e on e.tenant_id = sv.tenant_id and e.id = sv.application_element_id
			where sv.tenant_id = $1 and lower(sv.name) = lower($2)`, ten.TenantID, servizio).Scan(&titolo); err != nil {
			t.Fatalf("servizio %s: %v", servizio, err)
		}
		if titolo == nil {
			return ""
		}
		return *titolo
	}
	nApps := func() int {
		return len(list(admin.do("GET", "/api/v1/architecture/applications?limit=500", nil, http.StatusOK)["items"]))
	}

	// Un servizio già associato a mano a PRE: l'inventario non lo sposta e non crea la sua applicazione.
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/services", map[string]any{"format": "regia.devsecops/v1", "name": "casa-manuale", "repository": "casa/manuale"}, http.StatusAccepted)
	var manID string
	for _, it := range list(admin.do("GET", "/api/v1/devsecops/config", nil, http.StatusOK)["services"]) {
		if m := it.(map[string]any); m["name"] == "casa-manuale" {
			manID = m["id"].(string)
		}
	}
	admin.do("PATCH", "/api/v1/devsecops/services/"+manID, map[string]any{"application": "PRE"}, http.StatusOK)

	invia := func(creaApp bool, serviceNames ...map[string]any) map[string]any {
		t.Helper()
		servizi := []any{}
		for _, s := range serviceNames {
			s["repository"] = "casa/infra"
			servizi = append(servizi, s)
		}
		corpo := map[string]any{"format": "regia.devsecops/v1", "source": "casa-infra", "services": servizi}
		if creaApp {
			corpo["create_applications"] = true
		}
		return bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/service-inventories", corpo, http.StatusOK)
	}
	sv := func(nome string, app ...string) map[string]any {
		m := map[string]any{"name": nome}
		if len(app) > 0 {
			m["application"], m["application_name"] = app[0], app[1]
		}
		return m
	}
	traefik, frigate := sv("casa-traefik", "TRAEFIK", "Traefik"), sv("casa-frigate")
	base := nApps()
	r := invia(true, sv("casa-manuale"), traefik, frigate, sv("casa-pre", "PRE", "Altro titolo"), sv("casa-esterna", "ESTERNA", "Esterna"))
	if nomi(r["applications_created"]) != "Traefik,casa-frigate" || nomi(r["applications_retired"]) != "" || nApps() != base+2 {
		t.Fatalf("primo invio: %v (applicazioni %d, prima %d)", r, nApps(), base)
	}
	if origine("TRAEFIK") != "third_party" || origine("casa-frigate") != "third_party" || origine("PRE") != "internal" || ciclo("TRAEFIK") != "run" || ciclo("PRE") != "" {
		t.Fatalf("origini e ciclo di vita: %s %s %s %s %q", origine("TRAEFIK"), origine("casa-frigate"), origine("PRE"), ciclo("TRAEFIK"), ciclo("PRE"))
	}
	if appsDi("casa-traefik") != "Traefik" || appsDi("casa-frigate") != "casa-frigate" || appsDi("casa-pre") != "Preesistente" || appsDi("casa-manuale") != "Preesistente" || appsDi("casa-esterna") != "Esterna" {
		t.Fatalf("associazioni: %q %q %q %q %q", appsDi("casa-traefik"), appsDi("casa-frigate"), appsDi("casa-pre"), appsDi("casa-manuale"), appsDi("casa-esterna"))
	}

	// Un secondo invio non duplica nulla.
	r = invia(true, sv("casa-manuale"), traefik, frigate, sv("casa-pre", "PRE", "Altro titolo"), sv("casa-esterna", "ESTERNA", "Esterna"))
	if nomi(r["applications_created"]) != "" || nApps() != base+2 {
		t.Fatalf("secondo invio: %v (applicazioni %d)", r, nApps())
	}

	// Tolti Frigate e il servizio di PRE: Frigate (creata dall'inventario) si ritira, PRE ed ESTERNA no.
	r = invia(true, sv("casa-manuale"), traefik, sv("casa-esterna", "ESTERNA", "Esterna"))
	if nomi(r["archived"]) != "casa-frigate,casa-pre" || nomi(r["applications_retired"]) != "casa-frigate" || ciclo("casa-frigate") != "retired" || ciclo("PRE") != "" || ciclo("ESTERNA") != "" {
		t.Fatalf("servizi tolti: %v (cicli %q %q %q)", r, ciclo("casa-frigate"), ciclo("PRE"), ciclo("ESTERNA"))
	}

	// Frigate torna: l'applicazione torna in esercizio.
	r = invia(true, sv("casa-manuale"), traefik, frigate, sv("casa-esterna", "ESTERNA", "Esterna"))
	if nomi(r["applications_restored"]) != "casa-frigate" || ciclo("casa-frigate") != "run" || nApps() != base+2 {
		t.Fatalf("ritorno: %v (ciclo %q)", r, ciclo("casa-frigate"))
	}

	// Senza create_applications l'inventario non tocca le applicazioni.
	r = invia(false, sv("casa-manuale"), traefik, sv("casa-esterna", "ESTERNA", "Esterna"))
	if nomi(r["archived"]) != "casa-frigate" || nomi(r["applications_retired"]) != "" || ciclo("casa-frigate") != "run" {
		t.Fatalf("senza create_applications: %v (ciclo %q)", r, ciclo("casa-frigate"))
	}
	invia(true, sv("casa-manuale"), traefik, frigate, sv("casa-esterna", "ESTERNA", "Esterna"))

	// Le viste filtrano per origine: Traefik (di terze parti) da una parte, il servizio di PRE dall'altra.
	now := time.Now().UTC().Truncate(time.Second).Format(time.RFC3339)
	for _, s := range []map[string]any{{"name": "casa-traefik", "repository": "casa/infra"}, {"name": "casa-manuale", "repository": "casa/manuale"}} {
		for _, p := range []struct {
			path string
			body map[string]any
		}{
			{"releases", map[string]any{"service": s, "version": "1.0.0", "environment": "prod", "at": now}},
			{"vuln-reports", map[string]any{"service": s, "version": "1.0.0", "scanner": "grype", "scanned_at": now,
				"vulnerabilities": []any{map[string]any{"id": "CVE-2026-70002", "severity": "critical", "package": "openssl", "version": "1.0.0", "layer": "os"}}}},
		} {
			p.body["format"] = "regia.devsecops/v1"
			bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/"+p.path, p.body, http.StatusAccepted)
		}
	}
	matrice := func(origin string) string {
		var s []string
		for _, a := range list(admin.do("GET", "/api/v1/devsecops/env-matrix?origin="+origin, nil, http.StatusOK)["apps"]) {
			m := a.(map[string]any)
			s = append(s, m["title"].(string)+":"+m["origin"].(string))
		}
		return strings.Join(s, ",")
	}
	if got := matrice(""); got != "Preesistente:internal,Traefik:third_party" {
		t.Fatalf("matrice senza filtro: %s", got)
	}
	if got := matrice("third_party"); got != "Traefik:third_party" {
		t.Fatalf("matrice di terze parti: %s", got)
	}
	if got := matrice("internal"); got != "Preesistente:internal" {
		t.Fatalf("matrice nostra: %s", got)
	}
	serviceFor := func(origin string) string {
		var s []string
		for _, it := range list(admin.do("GET", "/api/v1/devsecops/vuln/items?stage=all&limit=50&origin="+origin, nil, http.StatusOK)["items"]) {
			m := it.(map[string]any)
			s = append(s, m["service"].(string)+":"+m["application_origin"].(string))
		}
		return strings.Join(s, ",")
	}
	if got := serviceFor("third_party"); got != "casa-traefik:third_party" {
		t.Fatalf("vulnerabilità di terze parti: %s", got)
	}
	if got := serviceFor("internal"); got != "casa-manuale:internal" {
		t.Fatalf("vulnerabilità nostre: %s", got)
	}
	kpi := func(origin string) (int, int) {
		d := admin.do("GET", "/api/v1/devsecops/vuln/dashboard?origin="+origin, nil, http.StatusOK)
		return int(d["kpis"].(map[string]any)["open"].(float64)), int(d["third_party"].(map[string]any)["open"].(float64))
	}
	// Le terze parti si contano a prescindere dal filtro di origine.
	if o, tp := kpi(""); o != 2 || tp != 1 {
		t.Fatalf("contatori senza filtro: %d aperte, %d di terze parti", o, tp)
	}
	if o, tp := kpi("third_party"); o != 1 || tp != 1 {
		t.Fatalf("contatori di terze parti: %d aperte, %d di terze parti", o, tp)
	}
	if o, tp := kpi("internal"); o != 1 || tp != 1 {
		t.Fatalf("contatori nostri: %d aperte, %d di terze parti", o, tp)
	}

	// La panoramica non somma le CVE critiche del software di terze parti: le conta a parte.
	pan := admin.do("GET", "/api/v1/devsecops/overview", nil, http.StatusOK)
	kp := pan["kpis"].(map[string]any)
	// L'elenco parte da tutti i servizi non archiviati: la critica nostra (nel numero in testa) più
	// quella di terze parti (nel suo contatore), ciascuna una volta sola.
	if righe, _ := pan["critical"].([]any); len(righe) != 2 {
		t.Fatalf("panoramica: %d righe nell'elenco delle critiche, attese 2", len(righe))
	}
	if nostre, tp := int(kp["critical_cves"].(map[string]any)["now"].(float64)), int(kp["third_party_critical"].(float64)); nostre != 1 || tp != 1 {
		t.Fatalf("panoramica: %d critiche nostre, %d di terze parti", nostre, tp)
	}
}
