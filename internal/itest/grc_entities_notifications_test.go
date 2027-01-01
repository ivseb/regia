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
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Registro DORA delle entità (migrazione 0154) e modelli delle notifiche NIS2 e volontarie:
// anagrafica delle entità con LEI e madre, permessi, collegamento entità↔contratto, export del
// registro per entità e per entità e contratto; bozza NIS2 precompilata dai dati dell'incidente
// con le scadenze, notifiche volontarie DORA (minaccia significativa) e NIS2 secondo il regime.
func TestGRCEntitiesAndNotifications(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("ent-"+time.Now().Format("150405.000"), ".", "")
	provision := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, risk.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{
		Slug: slug, Name: "Entità", AdminEmail: "admin@" + slug + ".test", AdminPassword: testPassword, Provision: provision,
	}); err != nil {
		t.Fatal(err)
	}
	add := func(name string, in tenant.MemberInput) {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	add("rm", tenant.MemberInput{Roles: []string{"risk_manager"}, Groups: []string{"Risk management"}})
	add("im", tenant.MemberInput{Roles: []string{"incident_manager"}, Groups: []string{"Incident management"}})
	add("viewer", tenant.MemberInput{Roles: []string{"viewer"}})

	eng := engine.New()
	ap := approval.Register(eng)
	rk := risk.Register(eng, ap)
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	rk.Now = func() time.Time { return base }
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Work: work.Register(eng), Risk: rk,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	}).Handler())
	defer srv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	rm, im, viewer := u("rm"), u("im"), u("viewer")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }

	// --- Entità: LEI validato come per i fornitori, unico; una sola tiene il registro; la madre.
	const holderLEI, subLEI, parentLEI = "529900TESTENTITA0106", "529900TESTENTITA0203", "529900TESTPARENT0392"
	viewer.do("POST", "/api/v1/ict/entities", map[string]any{"lei": holderLEI, "name": "Banca Prova"}, http.StatusForbidden)
	im.do("POST", "/api/v1/ict/entities", map[string]any{"lei": holderLEI, "name": "Banca Prova"}, http.StatusForbidden)
	rm.do("POST", "/api/v1/ict/entities", map[string]any{"lei": "NONVALIDO", "name": "Banca Prova"}, http.StatusUnprocessableEntity)
	rm.do("POST", "/api/v1/ict/entities", map[string]any{"lei": holderLEI}, http.StatusUnprocessableEntity)
	holder := rm.do("POST", "/api/v1/ict/entities", map[string]any{"lei": strings.ToLower(holderLEI), "name": "Banca Prova S.p.A.", "country": "it",
		"entity_type": "ente creditizio", "competent_authority": "Banca d'Italia", "is_register_holder": true,
		"parent_lei": parentLEI, "parent_name": "Gruppo Prova Holding", "included_on": "2025-01-17"}, http.StatusCreated)
	if holder["lei"] != holderLEI || holder["country"] != "IT" || holder["is_register_holder"] != true || holder["in_scope"] != true || holder["parent_name"] != "Gruppo Prova Holding" {
		t.Fatalf("entità creata: %s", jsonString(holder))
	}
	rm.do("POST", "/api/v1/ict/entities", map[string]any{"lei": holderLEI, "name": "Doppione"}, http.StatusUnprocessableEntity)
	rm.do("POST", "/api/v1/ict/entities", map[string]any{"lei": subLEI, "name": "Prova Pagamenti", "included_on": "2026-01-01", "excluded_on": "2025-01-01"}, http.StatusUnprocessableEntity)
	sub := rm.do("POST", "/api/v1/ict/entities", map[string]any{"lei": subLEI, "name": "Prova Pagamenti S.r.l.", "country": "IT",
		"entity_type": "istituto di pagamento", "parent_lei": holderLEI, "is_register_holder": true}, http.StatusCreated)
	// La nuova entità che tiene il registro toglie il segno alla precedente; la madre si legge dal registro.
	if sub["parent_name"] != "Banca Prova S.p.A." || sub["is_register_holder"] != true {
		t.Fatalf("seconda entità: %s", jsonString(sub))
	}
	rm.do("PATCH", "/api/v1/ict/entities/"+sub["id"].(string), map[string]any{"parent_lei": subLEI}, http.StatusUnprocessableEntity)
	rm.do("PATCH", "/api/v1/ict/entities/"+holderLEI, map[string]any{"is_register_holder": true}, http.StatusOK)
	// Entità e registro dei contratti sono di chi legge fornitori e contratti: il Lettore no (lettura per modulo).
	viewer.do("GET", "/api/v1/ict/entities", nil, http.StatusForbidden)
	if code, _, _ := viewer.get("/api/v1/ict/register.csv?grain=entity"); code != http.StatusForbidden {
		t.Fatalf("il registro dei contratti a chi non legge i fornitori risponde %d", code)
	}
	ents := rm.do("GET", "/api/v1/ict/entities", nil, http.StatusOK)
	items := list(ents["items"])
	if len(items) != 2 || obj(items[0])["lei"] != holderLEI || obj(items[0])["is_register_holder"] != true || obj(items[1])["is_register_holder"] != false ||
		ents["can_edit"] != true || len(list(ents["entity_types"])) == 0 {
		t.Fatalf("elenco delle entità: %s", jsonString(ents))
	}

	// --- Entità ↔ contratto: per id o per LEI; un'entità inesistente non passa.
	prov := rm.do("POST", "/api/v1/ict/providers", map[string]any{"name": "Nuvola Prova", "country": "IT"}, http.StatusCreated)
	rm.do("POST", "/api/v1/ict/providers/"+prov["key"].(string)+"/contracts", map[string]any{"reference": "C-1", "entities": []string{"529900TESTPARENT0392"}}, http.StatusUnprocessableEntity)
	c1 := rm.do("POST", "/api/v1/ict/providers/"+prov["key"].(string)+"/contracts", map[string]any{"reference": "C-1", "service_type": "Cloud",
		"entities": []string{holderLEI, sub["id"].(string)}}, http.StatusCreated)
	if es := list(c1["entities"]); len(es) != 2 || obj(es[0])["lei"] != holderLEI {
		t.Fatalf("entità del contratto: %s", jsonString(c1))
	}
	rm.do("POST", "/api/v1/ict/providers/"+prov["key"].(string)+"/contracts", map[string]any{"reference": "C-2", "entities": []string{holderLEI}}, http.StatusCreated)
	if e := obj(list(rm.do("GET", "/api/v1/ict/entities", nil, http.StatusOK)["items"])[0]); len(list(e["contracts"])) != 2 {
		t.Fatalf("contratti dell'entità: %s", jsonString(e))
	}

	// --- Export: colonne nuove nel catalogo, grani entity ed entity_contract.
	cfg := viewer.do("GET", "/api/v1/risk-config", nil, http.StatusOK)
	if s := jsonString(cfg["column_catalog"]); !strings.Contains(s, "entity.lei") || !strings.Contains(s, "register.lei") || !strings.Contains(s, "entity.parent_lei") {
		t.Fatalf("catalogo delle colonne senza le entità: %s", s)
	}
	csvOf := func(q string) []string {
		out := strings.TrimPrefix(rm.raw("/api/v1/ict/register.csv?"+q, http.StatusOK), "\ufeff")
		return strings.Split(strings.TrimSpace(out), "\n")
	}
	if rows := csvOf("grain=entity&columns=register.lei,entity.lei,entity.name,entity.type,entity.parent_lei,entity.parent_name,entity.included_on"); len(rows) != 3 ||
		rows[0] != "LEI dell'entità che tiene il registro;LEI dell'entità;Nome dell'entità;Tipo di entità;LEI dell'entità madre;Entità madre;Data di inclusione nel perimetro" ||
		rows[1] != holderLEI+";"+holderLEI+";Banca Prova S.p.A.;ente creditizio;"+parentLEI+";Gruppo Prova Holding;2025-01-17" ||
		rows[2] != holderLEI+";"+subLEI+";Prova Pagamenti S.r.l.;istituto di pagamento;"+holderLEI+";Banca Prova S.p.A.;" {
		t.Fatalf("registro per entità: %q", rows)
	}
	if rows := csvOf("grain=entity_contract&columns=entity.lei,contract.reference,provider.name"); len(rows) != 4 ||
		rows[1] != holderLEI+";C-1;Nuvola Prova" || rows[2] != holderLEI+";C-2;Nuvola Prova" || rows[3] != subLEI+";C-1;Nuvola Prova" {
		t.Fatalf("registro per entità e contratto: %q", rows)
	}
	if rows := csvOf("columns=contract.reference,entity.lei"); len(rows) != 3 || rows[1] != "C-1;"+holderLEI+", "+subLEI {
		t.Fatalf("registro per contratto con le entità: %q", rows)
	}
	if code, _, _ := rm.get("/api/v1/ict/register.csv?grain=altro"); code != http.StatusUnprocessableEntity {
		t.Fatalf("grano inventato: %d", code)
	}

	// --- NIS2: un fermo di 5 ore è significativo (schema di partenza); DORA no (nessuna funzione critica).
	detected := base.Add(-3 * time.Hour)
	inc := im.do("POST", "/api/v1/incidents", map[string]any{"title": "Portale clienti fermo", "description": "Il portale non risponde.",
		"detected_at": detected.Format(time.RFC3339), "downtime_minutes": 300, "member_states": 2, "cause": "cyber"}, http.StatusCreated)
	key := inc["key"].(string)
	// Prima della classificazione: volontarie possibili (DORA attivo, nessun obbligo).
	vol := map[string]map[string]any{}
	for _, o := range list(inc["voluntary"]) {
		vol[obj(o)["key"].(string)] = obj(o)
	}
	if vol["dora_voluntary"]["available"] != true || vol["nis2_voluntary"]["available"] != true {
		t.Fatalf("notifiche volontarie prima della classificazione: %s", jsonString(inc["voluntary"]))
	}
	im.do("POST", "/api/v1/incidents/"+key+"/classify", nil, http.StatusOK)
	iv := im.do("GET", "/api/v1/incidents/"+key, nil, http.StatusOK)
	var preallarme, notifica map[string]any
	for _, n := range list(iv["notifications"]) {
		switch obj(n)["stage_key"] {
		case "early_warning":
			preallarme = obj(n)
		case "notification":
			notifica = obj(n)
		}
	}
	dueOf := func(n map[string]any) time.Time {
		s, _ := n["due_at"].(string)
		at, _ := time.Parse(time.RFC3339, s)
		return at
	}
	if preallarme == nil || notifica == nil || !dueOf(preallarme).Equal(detected.Add(24*time.Hour)) || !dueOf(notifica).Equal(detected.Add(72*time.Hour)) {
		t.Fatalf("notifiche NIS2 e scadenze: %s", jsonString(iv["notifications"]))
	}
	viewer.do("GET", "/api/v1/regulatory-notifications/"+preallarme["id"].(string)+"/template", nil, http.StatusForbidden)
	tpl := im.do("GET", "/api/v1/regulatory-notifications/"+preallarme["id"].(string)+"/template", nil, http.StatusOK)
	fields := map[string]map[string]any{}
	maxSection := 0.0
	for _, f := range list(tpl["fields"]) {
		fields[obj(f)["num"].(string)] = obj(f)
		maxSection = max(maxSection, obj(f)["section"].(float64))
	}
	if obj(tpl["template"])["key"] != "nis2" || obj(tpl["template"])["recipient"] != "CSIRT" || maxSection != 2 ||
		fields["1.1"]["value"] != "preallarme" || fields["1.10"]["value"] != key || fields["1.3"]["value"] != "Banca Prova S.p.A." ||
		fields["1.3"]["status"] != "da_verificare" || fields["1.4"]["value"] != holderLEI || fields["2.1"]["value"] != detected.Format("2006-01-02T15:04:05Z") ||
		!strings.HasPrefix(fields["2.3"]["value"].(string), "sì") || !strings.HasPrefix(fields["2.4"]["value"].(string), "sì") ||
		fields["1.5"]["status"] != "mancante" || !strings.Contains(tpl["markdown"].(string), "## Preallarme (entro 24 ore)") ||
		!strings.Contains(tpl["markdown"].(string), "da verificare") {
		t.Fatalf("modello NIS2 del preallarme: %s", jsonString(tpl))
	}
	tpl = im.do("GET", "/api/v1/regulatory-notifications/"+notifica["id"].(string)+"/template", nil, http.StatusOK)
	if !strings.Contains(tpl["markdown"].(string), "## Notifica dell'incidente (entro 72 ore)") || !strings.Contains(tpl["markdown"].(string), "fermo del servizio: 300 minuti") {
		t.Fatalf("modello NIS2 della notifica: %s", tpl["markdown"])
	}

	// --- Volontarie dopo la classificazione: NIS2 è già obbligatoria, DORA (minaccia) si crea una volta.
	iv = im.do("GET", "/api/v1/incidents/"+key, nil, http.StatusOK)
	for _, o := range list(iv["voluntary"]) {
		vol[obj(o)["key"].(string)] = obj(o)
	}
	if vol["nis2_voluntary"]["reason"] != "mandatory" || vol["dora_voluntary"]["available"] != true {
		t.Fatalf("notifiche volontarie dopo la classificazione: %s", jsonString(iv["voluntary"]))
	}
	viewer.do("POST", "/api/v1/incidents/"+key+"/voluntary-notifications", map[string]any{"kind": "dora_voluntary"}, http.StatusForbidden)
	im.do("POST", "/api/v1/incidents/"+key+"/voluntary-notifications", map[string]any{"kind": "nis2_voluntary"}, http.StatusUnprocessableEntity)
	im.do("POST", "/api/v1/incidents/"+key+"/voluntary-notifications", map[string]any{"kind": "altro"}, http.StatusUnprocessableEntity)
	vn := im.do("POST", "/api/v1/incidents/"+key+"/voluntary-notifications", map[string]any{"kind": "dora_voluntary"}, http.StatusCreated)
	if vn["due_at"] != nil || vn["status"] != "pending" || vn["stage_name"] != "Notifica volontaria" || vn["scheme_key"] != "dora_voluntary" {
		t.Fatalf("notifica volontaria DORA: %s", jsonString(vn))
	}
	im.do("POST", "/api/v1/incidents/"+key+"/voluntary-notifications", map[string]any{"kind": "dora_voluntary"}, http.StatusUnprocessableEntity)
	tpl = im.do("GET", "/api/v1/regulatory-notifications/"+vn["id"].(string)+"/template", nil, http.StatusOK)
	fields = map[string]map[string]any{}
	for _, f := range list(tpl["fields"]) {
		fields[obj(f)["num"].(string)] = obj(f)
	}
	if obj(tpl["template"])["voluntary"] != true || fields["1.2"]["value"] != holderLEI || fields["1.4"]["value"] != "Banca d'Italia" ||
		fields["2.1"]["value"] != key || fields["2.6"]["value"] != "attiva" {
		t.Fatalf("modello della notifica volontaria DORA: %s", jsonString(tpl))
	}
	// La volontaria si prepara e si registra come le altre; la riclassificazione non la tocca.
	im.do("PUT", "/api/v1/regulatory-notifications/"+vn["id"].(string)+"/draft", map[string]any{"content": tpl["markdown"]}, http.StatusOK)
	im.do("POST", "/api/v1/incidents/"+key+"/classify", nil, http.StatusOK)
	for _, n := range list(im.do("GET", "/api/v1/incidents/"+key, nil, http.StatusOK)["notifications"]) {
		if obj(n)["scheme_key"] == "dora_voluntary" && obj(n)["status"] != "draft" {
			t.Fatalf("la riclassificazione ha toccato la volontaria: %s", jsonString(n))
		}
	}

	// --- Senza lo schema DORA attivo (organizzazione non finanziaria) la minaccia DORA non si propone.
	for _, sc := range list(rm.do("GET", "/api/v1/risk-config", nil, http.StatusOK)["schemes"]) {
		if obj(sc)["key"] == "dora" {
			s := obj(sc)
			s["active"] = false
			im.do("PUT", "/api/v1/risk-config/schemes/dora", s, http.StatusOK)
		}
	}
	inc2 := im.do("POST", "/api/v1/incidents", map[string]any{"title": "Tentativo di phishing", "detected_at": base.Add(-time.Hour).Format(time.RFC3339)}, http.StatusCreated)
	for _, o := range list(inc2["voluntary"]) {
		if obj(o)["key"] == "dora_voluntary" && obj(o)["reason"] != "regime_inactive" {
			t.Fatalf("minaccia DORA senza il regime: %s", jsonString(o))
		}
	}
	nv := im.do("POST", "/api/v1/incidents/"+inc2["key"].(string)+"/voluntary-notifications", map[string]any{"kind": "nis2_voluntary"}, http.StatusCreated)
	tpl = im.do("GET", "/api/v1/regulatory-notifications/"+nv["id"].(string)+"/template", nil, http.StatusOK)
	if !strings.Contains(tpl["markdown"].(string), "minaccia informatica o quasi incidente") || !strings.Contains(tpl["markdown"].(string), "art. 30") {
		t.Fatalf("modello della notifica volontaria NIS2: %s", tpl["markdown"])
	}

	// --- Cancellare un'entità toglie i collegamenti ai contratti.
	viewer.do("DELETE", "/api/v1/ict/entities/"+sub["id"].(string), nil, http.StatusForbidden)
	rm.do("DELETE", "/api/v1/ict/entities/"+subLEI, nil, http.StatusNoContent)
	if c := list(rm.do("GET", "/api/v1/ict/contracts", nil, http.StatusOK)["items"]); len(c) != 2 || len(list(obj(c[0])["entities"])) != 1 {
		t.Fatalf("contratti dopo la cancellazione dell'entità: %s", jsonString(c))
	}
	// Il registro conserva il riferimento del contratto cancellato.
	rm.do("DELETE", "/api/v1/ict/contracts/"+c1["id"].(string), nil, http.StatusNoContent)
	if p := audited(t, t.Context(), "ict_contract.delete", c1["id"].(string)); p["reference"] != "C-1" {
		t.Fatalf("contratto cancellato nel registro: %v", p)
	}
}
