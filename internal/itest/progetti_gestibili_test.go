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

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/finance"
	"regia/internal/modules/projects"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/db"
	"regia/internal/platform/tenant"
)

// Schede dei progetti gestibili: rischi collegati al progetto e alla richiesta, responsabile e eliminazione di una
// voce del piano, epic esistente, richiesta tolta dal progetto, deliverable del fornitore. Ogni caso con i permessi:
// chi non pianifica (dev) e chi non gestisce i rischi non possono.
func TestProgettiGestibili(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("prg-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, finance.Provision, work.Provision, risk.Provision, projects.Provision}
	ten, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Gestibili", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov})
	if err != nil {
		t.Fatal(err)
	}
	for name, roles := range map[string][]string{"pm": {"viewer"}, "dev": {"editor"}, "vendor": nil} {
		if _, err := tenant.AddMember(ctx, d, tenant.MemberInput{TenantSlug: slug, Email: name + "@" + slug + ".test", Name: name,
			Password: testPassword, Roles: roles}); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	srv := httptest.NewServer(api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: demand.Register(eng, ap), Arch: architecture.Register(eng),
		Work: work.Register(eng), Risk: risk.Register(eng, ap),
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour,
	}).Handler())
	defer srv.Close()
	u := map[string]*user{}
	for _, n := range []string{"admin", "pm", "dev", "vendor"} {
		u[n] = login(t, srv.URL, n+"@"+slug+".test", testPassword)
	}
	admin, pm, dev, vendor := u["admin"], u["pm"], u["dev"], u["vendor"]
	run := func(fn func(tx pgx.Tx) error) error { return d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn) }
	_ = run

	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale", "template": "contract", "no_phases": true,
		"start": "2027-01-04", "end": "2027-06-30"}, http.StatusCreated)
	pk := pj["key"].(string)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": pm.member, "replace": true}, http.StatusOK)

	// --- B2: un rischio si collega al progetto e alla richiesta; solo chi gestisce i rischi ----------------------
	rk := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Ritardo del fornitore", "category": "terze parti"}, http.StatusCreated)["key"].(string)
	dev.do("POST", "/api/v1/risks/"+rk+"/links", map[string]any{"target": pk}, http.StatusForbidden)
	admin.do("POST", "/api/v1/risks/"+rk+"/links", map[string]any{"target": pk}, http.StatusOK)
	over := func() []any {
		return admin.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)["risks"].([]any)
	}
	if rs := over(); len(rs) != 1 || rs[0].(map[string]any)["via"] != pk {
		t.Fatalf("B2: la Panoramica dovrebbe mostrare il rischio legato al progetto, trovato %v", rs)
	}
	if tg := admin.do("GET", "/api/v1/risks/"+rk, nil, http.StatusOK)["targets"].([]any); len(tg) != 1 {
		t.Errorf("B2: la pagina del rischio mostra il progetto fra i bersagli, trovati %v", tg)
	}
	dev.do("DELETE", "/api/v1/risks/"+rk+"/links/"+pk, nil, http.StatusForbidden)
	// Il project manager collega ai suoi progetti e toglie solo ciò che ha collegato lui; altrove e su altre cose no.
	view := func(who *user) (bool, map[string]bool) {
		o := who.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)
		own := map[string]bool{}
		for _, x := range o["numbers"].(map[string]any)["risks"].([]any) {
			m := x.(map[string]any)
			own[m["key"].(string)] = m["own_link"] == true
		}
		return o["can_link_risks"].(bool), own
	}
	pmRisk := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Dati di prova in ritardo"}, http.StatusCreated)["key"].(string)
	otherPk := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Altro", "template": "contract", "no_phases": true,
		"start": "2027-01-04", "end": "2027-06-30"}, http.StatusCreated)["key"].(string)
	pmReq := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Altra richiesta"}, http.StatusCreated)["key"].(string)
	pm.do("POST", "/api/v1/risks/"+pmRisk+"/links", map[string]any{"target": otherPk}, http.StatusForbidden)
	pm.do("POST", "/api/v1/risks/"+pmRisk+"/links", map[string]any{"target": pmReq}, http.StatusForbidden)
	pm.do("POST", "/api/v1/risks/"+pmRisk+"/links", map[string]any{"target": pk}, http.StatusOK)
	if can, own := view(pm); !can || !own[pmRisk] || own[rk] {
		t.Errorf("B2: il project manager collega rischi e riconosce i suoi collegamenti, trovato %v %v", can, own)
	}
	if can, _ := view(dev); can {
		t.Errorf("B2: chi non è project manager non collega rischi")
	}
	if can, _ := view(admin); !can {
		t.Errorf("B2: l'amministratore collega rischi")
	}
	// Lettura per modulo (rbac/letture.go): il project manager qui è un Lettore e non legge i rischi. Li cerca per
	// titolo per collegarli (chiave e titolo, non il registro), collegando non riceve la vista del rischio, in
	// Panoramica li vede in breve e la scheda gli dice quale permesso serve. Chi non è project manager non cerca.
	for who, want := range map[*user]bool{pm: true, admin: false} {
		for _, x := range who.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)["risks"].([]any) {
			if m := x.(map[string]any); (m["no_access"] == true) != want || m["title"] == "" {
				t.Errorf("B2: il rischio %v in Panoramica ha no_access %v, atteso %v", m["key"], m["no_access"], want)
			}
		}
	}
	found := pm.do("GET", "/api/v1/risks/linkable?q=prova", nil, http.StatusOK)["items"].([]any)
	if len(found) != 1 || found[0].(map[string]any)["key"] != pmRisk || found[0].(map[string]any)["title"] != "Dati di prova in ritardo" {
		t.Errorf("S2: il project manager cerca i rischi per titolo, trovato %v", found)
	}
	dev.do("GET", "/api/v1/risks/linkable?q=prova", nil, http.StatusForbidden)
	vendor.do("GET", "/api/v1/risks/linkable?q=prova", nil, http.StatusForbidden)
	if reg := pm.do("GET", "/api/v1/risks", nil, http.StatusOK); len(reg["items"].([]any)) != 0 || reg["partial"] != true {
		t.Errorf("S2: il project manager non legge il registro dei rischi, trovato %v", reg)
	}
	if denied := pm.doRaw("GET", "/api/v1/risks/"+pmRisk, nil); denied.status != http.StatusForbidden || !strings.Contains(string(denied.body), "risk.read") {
		t.Errorf("S2: la scheda del rischio dice quale permesso serve, trovato %d %s", denied.status, denied.body)
	}
	if again := pm.do("POST", "/api/v1/risks/"+rk+"/links", map[string]any{"target": pk}, http.StatusOK); again["key"] != rk || again["title"] != nil && again["title"] != "" {
		t.Errorf("S2: collegando, il project manager riceve solo la chiave del rischio, trovato %v", again)
	}
	pm.do("DELETE", "/api/v1/risks/"+rk+"/links/"+pk, nil, http.StatusForbidden)
	pm.do("PATCH", "/api/v1/risks/"+pmRisk, map[string]any{"title": "Cambiato"}, http.StatusForbidden)
	pm.do("DELETE", "/api/v1/risks/"+pmRisk+"/links/"+pk, nil, http.StatusOK)
	admin.do("DELETE", "/api/v1/risks/"+rk+"/links/"+pk, nil, http.StatusOK)
	if rs := over(); len(rs) != 0 {
		t.Errorf("B2: tolto il collegamento il riquadro è vuoto, trovati %v", rs)
	}
	// Anche in creazione, e con la richiesta.
	req := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo portale"}, http.StatusCreated)
	rk2 := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Costi fuori controllo", "targets": []string{pk, req["key"].(string)}}, http.StatusCreated)["key"].(string)
	if tg := admin.do("GET", "/api/v1/risks/"+rk2, nil, http.StatusOK)["targets"].([]any); len(tg) != 2 {
		t.Errorf("B2: il rischio creato col progetto e la richiesta ha due bersagli, trovati %v", tg)
	}
	// Un'altra specie di elemento resta fuori.
	admin.do("POST", "/api/v1/risks/"+rk+"/links", map[string]any{"target": rk2}, http.StatusUnprocessableEntity)

	// --- B3: responsabile di work package e attività ----------------------------------------------------------
	wp := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Sviluppo",
		"delivery_mode": "supplier", "start": "2027-02-01", "end": "2027-05-31"}, http.StatusCreated)
	wpID := wp["id"].(string)
	dev.do("PATCH", "/api/v1/plan-items/"+wpID, map[string]any{"assignee_id": dev.member}, http.StatusForbidden)
	if it := pm.do("PATCH", "/api/v1/plan-items/"+wpID, map[string]any{"assignee_id": dev.member}, http.StatusOK); it["assignee_id"] != dev.member {
		t.Errorf("B3: il responsabile impostato dal PM non risulta: %v", it["assignee_id"])
	}
	if it := pm.do("PATCH", "/api/v1/plan-items/"+wpID, map[string]any{"assignee_id": ""}, http.StatusOK); it["assignee_id"] != nil {
		t.Errorf("B3: togliere il responsabile lo azzera: %v", it["assignee_id"])
	}
	// B42: la stima della voce si svuota (clear); un numero che manca dalla modifica resta com'è.
	if it := pm.do("PATCH", "/api/v1/plan-items/"+wpID, map[string]any{"estimate_effort_days": 30}, http.StatusOK); it["estimate_effort_days"] != float64(30) {
		t.Errorf("B42: stima del work package: %v", it["estimate_effort_days"])
	}
	if it := pm.do("PATCH", "/api/v1/plan-items/"+wpID, map[string]any{"title": "Sviluppo"}, http.StatusOK); it["estimate_effort_days"] != float64(30) {
		t.Errorf("B42: una modifica che non cita la stima la lascia: %v", it["estimate_effort_days"])
	}
	if it := pm.do("PATCH", "/api/v1/plan-items/"+wpID, map[string]any{"clear": []string{"estimate_effort_days"}}, http.StatusOK); it["estimate_effort_days"] != nil {
		t.Errorf("B42: la stima del work package non si svuota: %v", it["estimate_effort_days"])
	}
	pm.do("PATCH", "/api/v1/plan-items/"+wpID, map[string]any{"clear": []string{"weight"}}, http.StatusUnprocessableEntity)
	pm.do("PATCH", "/api/v1/plan-items/"+wpID, map[string]any{"estimate_effort_days": 5, "clear": []string{"estimate_effort_days"}}, http.StatusUnprocessableEntity)

	// --- B15: deliverable del fornitore, modifica e annullamento ----------------------------------------------
	admin.do("PUT", "/api/v1/plan-items/"+wpID+"/supplier", map[string]any{"contract_amount_cents": 1000000, "contact_id": vendor.member, "supplier_updates": true}, http.StatusOK)
	sv := pm.do("POST", "/api/v1/plan-items/"+wpID+"/deliverables", map[string]any{"title": "Manuale"}, http.StatusCreated)
	delID := sv["deliverables"].([]any)[0].(map[string]any)["id"].(string)
	dev.do("PATCH", "/api/v1/deliverables/"+delID, map[string]any{"title": "Abusivo"}, http.StatusForbidden)
	pm.do("PATCH", "/api/v1/deliverables/"+delID, map[string]any{"title": " "}, http.StatusUnprocessableEntity)
	sv = pm.do("PATCH", "/api/v1/deliverables/"+delID, map[string]any{"title": "Manuale d'uso", "due": "2027-03-15"}, http.StatusOK)
	if d0 := sv["deliverables"].([]any)[0].(map[string]any); d0["title"] != "Manuale d'uso" || d0["due"] != "2027-03-15" {
		t.Errorf("B15: titolo e scadenza non cambiati: %v", d0)
	}
	vendor.do("POST", "/api/v1/deliverables/"+delID+"/deliver", map[string]any{"note": "v1"}, http.StatusOK)
	pm.do("PATCH", "/api/v1/deliverables/"+delID, map[string]any{"title": "Dopo la consegna"}, http.StatusUnprocessableEntity)

	// --- B6: l'autore di un documento del piano (qui il deliverable è del fornitore, non un documento: non si trova) ------------------------
	pm.do("PUT", "/api/v1/deliverables/"+delID+"/author", map[string]any{"member_id": dev.member}, http.StatusNotFound)
	pm.do("PUT", "/api/v1/deliverables/"+delID+"/author", map[string]any{}, http.StatusUnprocessableEntity)

	// --- B16: epic esistente (il work package è a fornitore: l'epic serve solo agli agili) ---------------------
	dev.do("POST", "/api/v1/plan-items/"+wpID+"/epics", map[string]any{"epic": "EPIC-1"}, http.StatusForbidden)
	pm.do("POST", "/api/v1/plan-items/"+wpID+"/epics", map[string]any{"epic": "NONESISTE-1"}, http.StatusNotFound)
	dev.do("DELETE", "/api/v1/plan-items/"+wpID+"/epics/EPIC-1", nil, http.StatusForbidden)

	// --- B4: togliere una richiesta dal progetto ----------------------------------------------------------------
	dev.do("DELETE", "/api/v1/projects/"+pk+"/requests/"+req["key"].(string), nil, http.StatusForbidden)
	pm.do("DELETE", "/api/v1/projects/"+pk+"/requests/"+req["key"].(string), nil, http.StatusUnprocessableEntity) // non è collegata

	// --- B5: eliminare una voce del piano -----------------------------------------------------------------------
	act := admin.do("POST", "/api/v1/projects/"+pk+"/items", map[string]any{"kind": "work_package", "title": "Da togliere",
		"delivery_mode": "waterfall", "start": "2027-02-01", "end": "2027-02-26"}, http.StatusCreated)
	actID := act["id"].(string)
	dev.do("DELETE", "/api/v1/plan-items/"+actID, nil, http.StatusForbidden)
	pm.do("DELETE", "/api/v1/plan-items/"+actID, nil, http.StatusNoContent)
	admin.do("GET", "/api/v1/plan-items/"+actID, nil, http.StatusNotFound)
}
