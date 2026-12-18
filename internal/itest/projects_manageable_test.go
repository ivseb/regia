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
	for name, roles := range map[string][]string{"pm": {"viewer"}, "pm2": {"viewer"}, "pmg": {"viewer"}, "dev": {"editor"}, "vendor": nil} {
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
	for _, n := range []string{"admin", "pm", "pm2", "pmg", "dev", "vendor"} {
		u[n] = login(t, srv.URL, n+"@"+slug+".test", testPassword)
	}
	admin, pm, dev, vendor := u["admin"], u["pm"], u["dev"], u["vendor"]
	run := func(fn func(tx pgx.Tx) error) error { return d.InTenant(ctx, ten.TenantID, db.TenantOpts{}, fn) }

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
	// Lettura per modulo (rbac/reads.go): il project manager qui è un Lettore e non legge il registro dei rischi.
	// Legge però i rischi collegati ai progetti di cui è project manager, anche se collegati da altri: in
	// Panoramica sono collegamenti che si aprono, la scheda risponde, il registro e la ricerca gli danno quelli e
	// solo quelli. Resta una lettura: non li modifica e toglie solo i collegamenti che ha messo lui.
	for _, who := range []*user{pm, admin} {
		rs := who.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)["risks"].([]any)
		if len(rs) != 2 {
			t.Errorf("S2: in Panoramica due rischi, trovati %v", rs)
		}
		for _, x := range rs {
			if m := x.(map[string]any); m["no_access"] == true || m["title"] == "" {
				t.Errorf("S2: il rischio %v in Panoramica si apre, trovato no_access %v", m["key"], m["no_access"])
			}
		}
	}
	riskKeys := func(who *user, path string) []string {
		var out []string
		for _, x := range who.do("GET", path, nil, http.StatusOK)["items"].([]any) {
			out = append(out, x.(map[string]any)["key"].(string))
		}
		slices.Sort(out)
		return out
	}
	both := []string{rk, pmRisk}
	slices.Sort(both)
	lonely := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Rischio di nessun progetto"}, http.StatusCreated)["key"].(string)
	if view := pm.do("GET", "/api/v1/risks/"+rk, nil, http.StatusOK); view["element"].(map[string]any)["title"] != "Ritardo del fornitore" {
		t.Errorf("S2: il project manager apre il rischio collegato da altri al suo progetto, trovato %v", view["element"])
	}
	pm.do("GET", "/api/v1/elements/"+rk, nil, http.StatusOK)
	if reg := pm.do("GET", "/api/v1/risks", nil, http.StatusOK); reg["partial"] != true || !slices.Equal(riskKeys(pm, "/api/v1/risks"), both) {
		t.Errorf("S2: il registro del project manager ha i rischi dei suoi progetti e solo quelli, trovato %v", riskKeys(pm, "/api/v1/risks"))
	}
	if got := riskKeys(pm, "/api/v1/elements?q=tipo:%20risk"); !slices.Equal(got, both) {
		t.Errorf("S2: la ricerca del project manager trova i rischi dei suoi progetti e solo quelli, trovato %v", got)
	}
	if denied := pm.doRaw("GET", "/api/v1/risks/"+lonely, nil); denied.status != http.StatusForbidden || !strings.Contains(denied.body, "Vedere i rischi") {
		t.Errorf("S2: un rischio di nessun suo progetto non si apre e dice quale permesso serve, trovato %d %s", denied.status, denied.body)
	}
	pm.raw("/api/v1/risks.csv", http.StatusForbidden)
	// Il project manager di un altro progetto e chi non lo è di nessuno non aprono questi rischi.
	pm2, pmg := u["pm2"], u["pmg"]
	admin.do("PUT", "/api/v1/elements/"+otherPk+"/stakeholders/project_manager", map[string]any{"reason": "prova", "member_id": pm2.member, "replace": true}, http.StatusOK)
	otherRisk := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Rischio dell'altro progetto", "targets": []string{otherPk}}, http.StatusCreated)["key"].(string)
	for _, who := range []*user{pm2, pmg} {
		who.do("GET", "/api/v1/risks/"+rk, nil, http.StatusForbidden)
		who.do("GET", "/api/v1/elements/"+pmRisk, nil, http.StatusForbidden)
	}
	if got := riskKeys(pm2, "/api/v1/risks"); !slices.Equal(got, []string{otherRisk}) {
		t.Errorf("S2: il project manager dell'altro progetto vede solo i rischi del suo, trovato %v", got)
	}
	pm.do("GET", "/api/v1/risks/"+otherRisk, nil, http.StatusForbidden)
	if got := riskKeys(pmg, "/api/v1/elements?q=tipo:%20risk"); len(got) != 0 {
		t.Errorf("S2: chi non è project manager non trova rischi, trovato %v", got)
	}
	// Il ruolo dato per gruppo conta come quello personale (la pagina dei ruoli dà il project manager a una
	// persona: qui il gruppo si scrive nel database, la regola lo deve rispettare lo stesso).
	grp := admin.do("POST", "/api/v1/admin/groups", map[string]any{"name": "Ufficio progetti"}, http.StatusCreated)["id"].(string)
	admin.do("POST", "/api/v1/admin/groups/"+grp+"/members", map[string]any{"member_id": pmg.member}, http.StatusNoContent)
	if _, err := d.Owner.Exec(ctx, `insert into stakeholders (tenant_id, element_id, role_id, group_id)
		select e.tenant_id, e.id, r.id, $3::uuid from elements e join stakeholder_roles r on r.tenant_id = e.tenant_id and r.key = 'project_manager'
		where e.tenant_id = $1 and e.ref = $2`, ten.TenantID, pk, grp); err != nil {
		t.Fatal(err)
	}
	if view := pmg.do("GET", "/api/v1/risks/"+rk, nil, http.StatusOK); view["element"].(map[string]any)["title"] != "Ritardo del fornitore" {
		t.Errorf("S2: il project manager per gruppo apre i rischi del progetto, trovato %v", view["element"])
	}
	admin.do("DELETE", "/api/v1/admin/groups/"+grp+"/members/"+pmg.member, nil, http.StatusNoContent)
	pmg.do("GET", "/api/v1/risks/"+rk, nil, http.StatusForbidden)
	// I rischi delle richieste del progetto: la Panoramica li mostra, quindi si aprono anche quelli.
	linkedReq := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Richiesta del progetto"}, http.StatusCreated)["key"].(string)
	reqRisk := admin.do("POST", "/api/v1/risks", map[string]any{"title": "Rischio della richiesta", "targets": []string{linkedReq}}, http.StatusCreated)["key"].(string)
	pm.do("GET", "/api/v1/risks/"+reqRisk, nil, http.StatusForbidden)
	if err := run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `insert into project_requests (tenant_id, project_id, request_id)
			select app_tenant(), p.id, r.id from elements p, elements r where p.ref = $1 and r.ref = $2`, pk, linkedReq)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	pm.do("GET", "/api/v1/risks/"+reqRisk, nil, http.StatusOK)
	pm2.do("GET", "/api/v1/risks/"+reqRisk, nil, http.StatusForbidden)
	for _, x := range pm.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)["risks"].([]any) {
		if m := x.(map[string]any); m["no_access"] == true {
			t.Errorf("S2: il rischio %v (anche della richiesta) in Panoramica si apre", m["key"])
		}
	}
	if err := run(func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `delete from project_requests where request_id = (select id from elements where ref = $1)`, linkedReq)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	pm.do("GET", "/api/v1/risks/"+reqRisk, nil, http.StatusForbidden)
	// Chi smette di essere project manager smette di leggere.
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"reason": "cambio", "member_id": pm2.member, "replace": true}, http.StatusOK)
	pm.do("GET", "/api/v1/risks/"+rk, nil, http.StatusForbidden)
	if got := riskKeys(pm, "/api/v1/risks"); len(got) != 0 {
		t.Errorf("S2: tolto il ruolo, il registro dell'ex project manager è vuoto, trovato %v", got)
	}
	pm2.do("GET", "/api/v1/risks/"+rk, nil, http.StatusOK)
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/project_manager", map[string]any{"reason": "ritorno", "member_id": pm.member, "replace": true}, http.StatusOK)
	if _, err := d.Owner.Exec(ctx, `delete from stakeholders where tenant_id = $1 and group_id = $2`, ten.TenantID, grp); err != nil {
		t.Fatal(err)
	}
	found := pm.do("GET", "/api/v1/risks/linkable?q=prova", nil, http.StatusOK)["items"].([]any)
	if len(found) != 1 || found[0].(map[string]any)["key"] != pmRisk || found[0].(map[string]any)["title"] != "Dati di prova in ritardo" {
		t.Errorf("S2: il project manager cerca i rischi per titolo, trovato %v", found)
	}
	dev.do("GET", "/api/v1/risks/linkable?q=prova", nil, http.StatusForbidden)
	vendor.do("GET", "/api/v1/risks/linkable?q=prova", nil, http.StatusForbidden)
	// Collegando un rischio che non leggeva, il project manager ne riceve la scheda (da quel momento lo legge);
	// togliendo il suo collegamento torna a riceverne solo la chiave.
	if linked := pm.do("POST", "/api/v1/risks/"+lonely+"/links", map[string]any{"target": pk}, http.StatusOK); linked["key"] != lonely || linked["element"] == nil {
		t.Errorf("S2: collegato al suo progetto, il project manager legge il rischio, trovato %v", linked)
	}
	if gone := pm.do("DELETE", "/api/v1/risks/"+lonely+"/links/"+pk, nil, http.StatusOK); gone["key"] != lonely || gone["element"] != nil {
		t.Errorf("S2: tolto il collegamento, al project manager torna solo la chiave, trovato %v", gone)
	}
	pm.do("GET", "/api/v1/risks/"+lonely, nil, http.StatusForbidden)
	pm.do("DELETE", "/api/v1/risks/"+rk+"/links/"+pk, nil, http.StatusForbidden)
	pm.do("PATCH", "/api/v1/risks/"+pmRisk, map[string]any{"title": "Cambiato"}, http.StatusForbidden)
	pm.do("PATCH", "/api/v1/risks/"+rk, map[string]any{"title": "Cambiato"}, http.StatusForbidden)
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
