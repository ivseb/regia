//go:build devtools

package itest

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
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
	"regia/internal/modules/devsecops"
	"regia/internal/modules/requirements"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
	"regia/migrations"
)

// Chiavi con prefisso per tipo (migrazione 0230, engine/keys.go): i tipi secondari standard
// nascono con il loro prefisso e una numerazione per organizzazione (WP-1, IMP-1, MS-1, EVI-1), il
// tipo principale dello spazio tiene la chiave dello spazio (DEM-1, PRJ-1); la rinumerazione degli
// elementi nati prima dà PREFISSO-1, -2 in ordine di creazione, tiene la chiave vecchia come alias
// e non tocca updated_at né la versione; una chiave vecchia porta ancora all'elemento dall'API,
// dalla ricerca e dai messaggi di commit; dopo la rinumerazione la creazione prosegue dal contatore;
// i prefissi non si usano come chiavi di spazio.
func TestChiaviPerTipo(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := "chiavi-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Chiavi", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: api.Provisioners()})
	if err != nil {
		t.Fatal(err)
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dm := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	rq := requirements.Register(eng, ap)
	dso := devsecops.Register(eng, rq)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dm, Arch: arc, Requirements: rq, Devsecops: dso,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	admin := login(t, srv.URL, "admin@"+slug+".test", testPassword)

	// --- 1. Il provisioning dà il prefisso fisso a ogni tipo standard ---------------------------
	prefixes := map[string]string{}
	rows, err := d.Owner.Query(ctx, `select key, coalesce(ref_prefix, '') from element_types where tenant_id = $1`, ten.TenantID)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var k, p string
		if err := rows.Scan(&k, &p); err != nil {
			t.Fatal(err)
		}
		prefixes[k] = p
	}
	rows.Close()
	for k, want := range engine.RefPrefixes {
		if got, ok := prefixes[k]; ok && got != want {
			t.Errorf("prefisso del tipo %s: %q, atteso %q", k, got, want)
		}
	}
	for _, k := range []string{"business_request", "project", "application", "control", "incident", "risk", "ict_provider", "story", "bug", "task", "epic"} {
		if p, ok := prefixes[k]; ok && p != "" {
			t.Errorf("il tipo %s deve tenere la chiave dello spazio, ha il prefisso %q", k, p)
		}
	}
	if t.Failed() {
		t.FailNow()
	}

	// --- 2. Le chiavi alla creazione -------------------------------------------------------------
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome\nBE,Backend\n"}, http.StatusOK)
	var appID, appKey string
	for _, a := range admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		if m := a.(map[string]any); m["code"] == "BE" {
			appID, appKey = m["id"].(string), m["key"].(string)
		}
	}
	if !strings.HasPrefix(appKey, "ARC-") {
		t.Fatalf("chiave dell'applicazione: %q", appKey)
	}
	br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Firma digitale"}, http.StatusCreated)
	reqKey := br["key"].(string)
	if !strings.HasPrefix(reqKey, "DEM-") {
		t.Fatalf("chiave della richiesta: %q", reqKey)
	}
	imp := admin.do("POST", "/api/v1/demand/requests/"+reqKey+"/impacts", map[string]any{"application_id": appID, "estimate_effort_days": 3}, http.StatusCreated)
	if imp["key"] != "IMP-1" {
		t.Fatalf("chiave dell'impatto: %v", imp["key"])
	}
	// L'impatto ha la sua chiave e non consuma il numero dello spazio: la richiesta dopo è la successiva, senza salti.
	var n int
	if _, err := fmt.Sscanf(reqKey, "DEM-%d", &n); err != nil {
		t.Fatal(err)
	}
	if next := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta subito dopo"}, http.StatusCreated)["key"]; next != fmt.Sprintf("DEM-%d", n+1) {
		t.Fatalf("dopo %s e un impatto la richiesta nuova è %v, attesa DEM-%d", reqKey, next, n+1)
	}

	actor := func(adminID string) engine.Actor {
		return engine.Actor{MemberID: adminID, Permissions: []string{"*"}}
	}
	create := func(space, typ, title string) string {
		t.Helper()
		var key string
		if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, adminID string) error {
			el, err := eng.Create(ctx, tx, actor(adminID), engine.CreateInput{SpaceKey: space, TypeKey: typ, Title: title})
			if err != nil {
				return err
			}
			key = el.Key
			return nil
		}); err != nil {
			t.Fatalf("creazione %s in %s: %v", typ, space, err)
		}
		return key
	}
	proj := create("PRJ", "project", "Portale B2B")
	wp1 := create("PRJ", "work_package", "Integrazione")
	wp2 := create("PRJ", "work_package", "Collaudo")
	ms := create("PRJ", "milestone", "Avvio")
	ev := create("GRC", "evidence", "Verbale")
	if !strings.HasPrefix(proj, "PRJ-") || wp1 != "WP-1" || wp2 != "WP-2" || ms != "MS-1" || ev != "EVI-1" {
		t.Fatalf("chiavi alla creazione: progetto %s, work package %s %s, milestone %s, evidenza %s", proj, wp1, wp2, ms, ev)
	}
	if got := admin.do("GET", "/api/v1/elements/"+wp2, nil, http.StatusOK)["element"].(map[string]any); got["key"] != "WP-2" || got["type"] != "work_package" {
		t.Fatalf("lettura per chiave nuova: %v", got)
	}

	// --- 3. Rinumerazione degli elementi nati prima ----------------------------------------------
	// Due deliverable come prima della migrazione: chiave dello spazio, tipo senza prefisso, nessun
	// alias e nessun contatore.
	d1 := create("PRJ", "deliverable", "Manuale")
	d2 := create("PRJ", "deliverable", "Piano di test")
	var old1, old2 string
	var updBefore time.Time
	var verBefore int
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		if _, err := tx.Exec(ctx, `select set_config('app.import', 'on', true)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update element_types set ref_prefix = null where key = 'deliverable'`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from element_key_aliases where element_id in (select e.id from elements e join element_types t on t.id = e.type_id where t.key = 'deliverable')`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `delete from element_ref_counters where type_id = (select id from element_types where key = 'deliverable')`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `update elements e set ref = s.key || '-' || e.number from spaces s where s.id = e.space_id and e.ref in ($1, $2)`, d1, d2); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `select (select ref from elements where title = 'Manuale'), (select ref from elements where title = 'Piano di test')`).Scan(&old1, &old2); err != nil {
			return err
		}
		return tx.QueryRow(ctx, `select updated_at, version from elements where ref = $1`, old1).Scan(&updBefore, &verBefore)
	}); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(old1, "PRJ-") || !strings.HasPrefix(old2, "PRJ-") {
		t.Fatalf("chiavi di prima simulate: %s %s", old1, old2)
	}
	var renumbered int
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		return tx.QueryRow(ctx, `select element_type_apply_ref_prefix(app_tenant(), (select id from element_types where key = 'deliverable'), 'DLV')`).Scan(&renumbered)
	}); err != nil {
		t.Fatal(err)
	}
	if renumbered != 2 {
		t.Fatalf("elementi rinumerati: %d", renumbered)
	}
	got1 := admin.do("GET", "/api/v1/elements/"+old1, nil, http.StatusOK)
	el1 := got1["element"].(map[string]any)
	if el1["key"] != "DLV-1" || el1["title"] != "Manuale" {
		t.Fatalf("la chiave vecchia %s non porta a DLV-1: %v", old1, el1)
	}
	if pk, _ := got1["previous_keys"].([]any); len(pk) != 1 || pk[0] != old1 {
		t.Fatalf("chiavi precedenti di DLV-1: %v", got1["previous_keys"])
	}
	if el2 := admin.do("GET", "/api/v1/elements/"+strings.ToLower(old2), nil, http.StatusOK)["element"].(map[string]any); el2["key"] != "DLV-2" {
		t.Fatalf("la chiave vecchia %s (minuscola) non porta a DLV-2: %v", old2, el2)
	}
	var updAfter time.Time
	var verAfter int
	var next int64
	if err := d.Owner.QueryRow(ctx, `select updated_at, version from elements where tenant_id = $1 and ref = 'DLV-1'`, ten.TenantID).Scan(&updAfter, &verAfter); err != nil {
		t.Fatal(err)
	}
	if !updAfter.Equal(updBefore) || verAfter != verBefore {
		t.Fatalf("la rinumerazione ha modificato l'elemento: updated_at %v → %v, versione %d → %d", updBefore, updAfter, verBefore, verAfter)
	}
	if err := d.Owner.QueryRow(ctx, `select c.next_number from element_ref_counters c join element_types t on t.tenant_id = c.tenant_id and t.id = c.type_id
		where c.tenant_id = $1 and t.key = 'deliverable'`, ten.TenantID).Scan(&next); err != nil || next != 3 {
		t.Fatalf("contatore dei deliverable: %d (%v)", next, err)
	}
	// Idempotente: una seconda volta non rinumera niente.
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		return tx.QueryRow(ctx, `select element_type_apply_ref_prefix(app_tenant(), (select id from element_types where key = 'deliverable'), 'DLV')`).Scan(&renumbered)
	}); err != nil || renumbered != 0 {
		t.Fatalf("seconda applicazione del prefisso: %d (%v)", renumbered, err)
	}
	// Dopo la rinumerazione la creazione prosegue dal contatore.
	if d3 := create("PRJ", "deliverable", "Rilascio"); d3 != "DLV-3" {
		t.Fatalf("deliverable dopo la rinumerazione: %s", d3)
	}

	// --- 4. Ricerca e query salvate con la chiave vecchia ----------------------------------------
	search := func(q string) []string {
		t.Helper()
		var keys []string
		for _, it := range admin.do("GET", "/api/v1/elements?q="+url.QueryEscape(q), nil, http.StatusOK)["items"].([]any) {
			keys = append(keys, it.(map[string]any)["key"].(string))
		}
		return keys
	}
	if got := search(old1); len(got) != 1 || got[0] != "DLV-1" {
		t.Fatalf("testo libero %s: %v", old1, got)
	}
	if got := search("chiave: " + old2); len(got) != 1 || got[0] != "DLV-2" {
		t.Fatalf("query «chiave: %s»: %v", old2, got)
	}
	if got := search("chiave: DLV-1..DLV-2"); len(got) != 2 || !slices.Contains(got, "DLV-1") || !slices.Contains(got, "DLV-2") {
		t.Fatalf("intervallo di chiavi con il prefisso del tipo: %v", got)
	}
	if got := search("chiave: " + wp2); len(got) != 1 || got[0] != wp2 {
		t.Fatalf("query «chiave: %s»: %v", wp2, got)
	}

	// --- 5. Un messaggio di commit con la chiave vecchia si collega ------------------------------
	tok := admin.do("POST", "/api/v1/me/tokens", map[string]any{"name": "Pipeline", "scopes": []string{"devsecops.write"}}, http.StatusCreated)["token"].(string)
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/services", map[string]any{"format": "regia.devsecops/v1", "name": "manuali", "repository": "acme/manuali"}, http.StatusAccepted)
	bearerDo(t, srv.URL, tok, "POST", "/api/v1/devsecops/commits", map[string]any{"format": "regia.devsecops/v1",
		"service": map[string]any{"name": "manuali", "repository": "acme/manuali", "provider": "other"},
		"commits": []any{map[string]any{"sha": strings.Repeat("d", 40), "message": old1 + " aggiorna il manuale", "at": time.Now().UTC().Format(time.RFC3339)}}}, http.StatusAccepted)
	var linked string
	if err := d.Owner.QueryRow(ctx, `select e.ref from element_commits c join elements e on e.tenant_id = c.tenant_id and e.id = c.element_id
		where c.tenant_id = $1 and c.sha = $2`, ten.TenantID, strings.Repeat("d", 40)).Scan(&linked); err != nil || linked != "DLV-1" {
		t.Fatalf("commit con la chiave vecchia %s: legato a %q (%v)", old1, linked, err)
	}

	// --- 6. I prefissi non sono chiavi di spazio --------------------------------------------------
	res := admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "WP", "name": "Documenti dei work package"}, http.StatusUnprocessableEntity)
	if res["code"] != "validation.space_key_reserved" {
		t.Fatalf("spazio con la chiave WP: %v", res)
	}

	// --- 7. Uno spazio con la chiave di un prefisso viene rinominato e gli impatti vincono ------
	// Come prima della migrazione: uno spazio di documentazione «IMP» con le pagine IMP-1...IMP-3
	// e gli impatti con la chiave dello spazio delle richieste (DEM-n), tipo senza prefisso.
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "IMPX", "name": "Archivio importato"}, http.StatusCreated)
	for _, title := range []string{"Pagina uno", "Pagina due", "Pagina tre"} {
		admin.do("POST", "/api/v1/kb/spaces/IMPX/pages", map[string]any{"title": title, "body": "Testo."}, http.StatusCreated)
	}
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome\nFE,Frontend\nDB,Database\n"}, http.StatusOK)
	appIDs := map[string]string{}
	for _, a := range admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"].([]any) {
		m := a.(map[string]any)
		appIDs[m["code"].(string)] = m["id"].(string)
	}
	admin.do("POST", "/api/v1/demand/requests/"+reqKey+"/impacts", map[string]any{"application_id": appIDs["FE"], "estimate_effort_days": 5}, http.StatusCreated)
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		for _, q := range []string{
			`select set_config('app.import', 'on', true)`,
			`update element_types set ref_prefix = null where key = 'impact'`,
			`delete from element_key_aliases where element_id in (select e.id from elements e join element_types t on t.id = e.type_id where t.key = 'impact')`,
			`delete from element_ref_counters where type_id = (select id from element_types where key = 'impact')`,
			`update elements e set ref = s.key || '-' || e.number from spaces s, element_types t
				where s.id = e.space_id and t.id = e.type_id and t.key = 'impact'`,
			`update spaces set key = 'IMP' where key = 'IMPX'`,
			`update elements e set ref = 'IMP-' || e.number from spaces s where s.id = e.space_id and s.key = 'IMP'`,
		} {
			if _, err := tx.Exec(ctx, q); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if el := admin.do("GET", "/api/v1/elements/IMP-2", nil, http.StatusOK)["element"].(map[string]any); el["title"] != "Pagina due" {
		t.Fatalf("prima della rinumerazione IMP-2 è la pagina: %v", el)
	}
	if err := tenant.Apply(ctx, d, slug, func(tx pgx.Tx, _ string) error {
		return tx.QueryRow(ctx, `select element_type_apply_ref_prefix(app_tenant(), (select id from element_types where key = 'impact'), 'IMP')`).Scan(&renumbered)
	}); err != nil {
		t.Fatal(err)
	}
	if renumbered != 2 {
		t.Fatalf("impatti rinumerati: %d", renumbered)
	}
	var spaceKeys []string
	if err := d.Owner.QueryRow(ctx, `select coalesce(array_agg(key order by key), '{}') from spaces where tenant_id = $1 and key like 'IMP%'`, ten.TenantID).Scan(&spaceKeys); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(spaceKeys, []string{"IMP2"}) {
		t.Fatalf("spazio IMP dopo il prefisso: %v", spaceKeys)
	}
	for i, title := range []string{"Pagina uno", "Pagina due", "Pagina tre"} {
		key := "IMP2-" + string(rune('1'+i))
		if el := admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any); el["title"] != title || el["type"] != "page" {
			t.Fatalf("pagina %s: %v", key, el)
		}
	}
	for _, key := range []string{"IMP-1", "IMP-2"} {
		if el := admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["element"].(map[string]any); el["type"] != "impact" {
			t.Fatalf("%s deve essere un impatto: %v", key, el)
		}
	}
	// Le chiavi di prima delle pagine non restano come alias: IMP-3 non porta più alla pagina.
	admin.do("GET", "/api/v1/elements/IMP-3", nil, http.StatusNotFound)
	var pageAliases int
	if err := d.Owner.QueryRow(ctx, `select count(*) from element_key_aliases a join elements e on e.tenant_id = a.tenant_id and e.id = a.element_id
		join element_types t on t.tenant_id = e.tenant_id and t.id = e.type_id where a.tenant_id = $1 and t.key = 'page'`, ten.TenantID).Scan(&pageAliases); err != nil || pageAliases != 0 {
		t.Fatalf("alias delle pagine dello spazio rinominato: %d (%v)", pageAliases, err)
	}
	if imp3 := admin.do("POST", "/api/v1/demand/requests/"+reqKey+"/impacts", map[string]any{"application_id": appIDs["DB"], "estimate_effort_days": 1}, http.StatusCreated); imp3["key"] != "IMP-3" {
		t.Fatalf("impatto dopo la rinumerazione: %v", imp3["key"])
	}
	// --- Migrazione 0290 su dati di prima: gli impatti stavano nella numerazione dello spazio e la facevano saltare.
	// Li rimetto lì (dopo l'ultima richiesta, col contatore avanti) e rieseguo la migrazione: chiavi e date invariate,
	// la richiesta nuova è quella subito dopo l'ultima.
	var lastReq int64
	if err := d.Owner.QueryRow(ctx, `select max(e.number) from elements e join spaces s on s.id = e.space_id
		where e.tenant_id = $1 and s.key = 'DEM' and e.number < 1000000000`, ten.TenantID).Scan(&lastReq); err != nil {
		t.Fatal(err)
	}
	snapshot := func() string {
		var out string
		if err := d.Owner.QueryRow(ctx, `select coalesce(string_agg(e.ref || '@' || e.updated_at::text, ',' order by e.ref), '') from elements e
			join element_types t on t.id = e.type_id where e.tenant_id = $1 and t.ref_prefix is not null`, ten.TenantID).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	for _, q := range []string{
		`alter table elements disable trigger elements_updated`,
		`update elements e set number = $2 + 100 + (e.number - 1000000000) from element_types t
			where t.id = e.type_id and t.ref_prefix is not null and e.tenant_id = $1 and e.number >= 1000000000`,
		`alter table elements enable trigger elements_updated`,
		`update spaces set next_number = $2 + 500, next_aux_number = 1 where tenant_id = $1`,
	} {
		args := []any{ten.TenantID, lastReq}
		if strings.HasPrefix(q, "alter") {
			args = nil
		}
		if _, err := d.Owner.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot()
	body, err := migrations.FS.ReadFile("0290_numeri_delle_chiavi_senza_salti.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range strings.Split(string(body), ";\n") {
		if strings.TrimSpace(st) == "" || strings.Contains(st, "add column next_aux_number") {
			continue
		}
		if _, err := d.Owner.Exec(ctx, st); err != nil {
			t.Fatalf("migrazione 0290: %v\n%s", err, st)
		}
	}
	if after := snapshot(); after != before || before == "" {
		t.Fatalf("la migrazione ha cambiato chiavi o date degli elementi con prefisso:\nprima %s\ndopo  %s", before, after)
	}
	dopo := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Dopo la migrazione"}, http.StatusCreated)["key"]
	if dopo != fmt.Sprintf("DEM-%d", lastReq+1) {
		t.Fatalf("dopo la migrazione la richiesta nuova è %v, attesa DEM-%d", dopo, lastReq+1)
	}
	if imp4 := admin.do("POST", "/api/v1/demand/requests/"+dopo.(string)+"/impacts", map[string]any{"application_id": appID, "estimate_effort_days": 1}, http.StatusCreated); imp4["key"] != "IMP-4" {
		t.Fatalf("impatto dopo la migrazione: %v", imp4["key"])
	}
}
