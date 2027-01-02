//go:build devtools

package itest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"regia/internal/api"
	"regia/internal/modules/demandproject"
	"regia/internal/modules/regulated"
	"regia/internal/platform/tenant"
)

func phaseNames(def map[string]any) []string {
	var out []string
	for _, p := range def["phases"].([]any) {
		out = append(out, p.(map[string]any)["name"].(string))
	}
	return out
}

// Il giro del modello «Dal demand al progetto», dalla richiesta in bozza al progetto in esecuzione.
func TestDemandProjectModel(t *testing.T) {
	e := newDpEnv(t, "dpr")
	d := needDB(t)
	ctx := context.Background()
	admin, sponsor, membro, estraneo, lead, pmo := e.users["admin"], e.users["sponsor"], e.users["membro"], e.users["estraneo"], e.users["lead"], e.users["pmo"]
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	count := func(q string, args ...any) int {
		t.Helper()
		var n int
		if err := d.Owner.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	// Riapplicato non fa niente di nuovo: ogni voce è già presente, nessun processo lasciato indietro.
	var again *api.ModelResult
	if err := tenant.Apply(ctx, d, e.slug, func(tx pgx.Tx, adminID string) error {
		var err error
		again, err = api.ApplyModelFull(ctx, tx, adminID, demandproject.ModelKey)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	for _, it := range again.DemandProject.Items {
		if it.New {
			t.Errorf("la seconda applicazione ha creato di nuovo %s %s", it.Kind, it.Key)
		}
	}
	if len(again.DemandProject.Skipped) > 0 {
		t.Errorf("la seconda applicazione ha lasciato indietro %v", again.DemandProject.Skipped)
	}

	// --- I processi hanno il percorso nuovo ------------------------------------------------------
	reqDef := obj(admin.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)["current"])
	want := []string{"Bozza", "Candidata", "In messa a punto", "Verifica del budget", "In portafoglio", "In esecuzione", "Chiusa"}
	if got := phaseNames(reqDef); !slices.Equal(got[:len(want)], want) {
		t.Fatalf("fasi della richiesta: %v", got)
	}
	for _, off := range []string{"Respinta", "Ritirata", "Rimandata", "Sospesa"} {
		if !slices.Contains(phaseNames(reqDef), off) {
			t.Errorf("manca la fase fuori percorso %s", off)
		}
	}
	prjDef := obj(admin.do("GET", "/api/v1/processes/project_standard", nil, http.StatusOK)["current"])
	if got := phaseNames(prjDef); got[0] != "Disegno" || got[1] != "In pianificazione" || prjDef["initial"] != "Disegno" {
		t.Fatalf("fasi del progetto: %v (iniziale %v)", got, prjDef["initial"])
	}

	// Le regole portano il nome della valutazione, non la sua chiave.
	for _, r := range list(prjDef["rules"]) {
		if m := obj(r); strings.HasPrefix(m["key"].(string), "dp_valuta_") && strings.Contains(m["name"].(string), strings.TrimPrefix(m["key"].(string), "dp_valuta_")) {
			t.Errorf("il nome della regola mostra una chiave: %v", m["name"])
		}
	}
	// Un progetto coordinato dal solo PMO ha comunque chi compila le valutazioni.
	for _, rt := range list(admin.do("GET", "/api/v1/review-config", nil, http.StatusOK)["types"]) {
		m := obj(rt)
		if m["scope"] != "project" && m["scope"] != "work_package" {
			continue
		}
		owners := toStrings(m["owner_roles"])
		if i := slices.Index(owners, "project_manager"); i >= 0 && (i+1 >= len(owners) || owners[i+1] != "project_pmo") {
			t.Errorf("%v: dopo il project manager compila il PMO di progetto, non %v", m["key"], owners)
		}
	}

	// --- I ruoli ---------------------------------------------------------------------------------
	caps := map[string]map[string]any{}
	for _, r := range list(admin.do("GET", "/api/v1/admin/stakeholder-roles", nil, http.StatusOK)["items"]) {
		caps[obj(r)["key"].(string)] = obj(obj(r)["capabilities"])
	}
	if c := caps["project_pmo"]; c == nil || c["plans"] != true || c["single"] != true || c["manages_documents"] != true || !slices.Contains(list(c["appointed_by"]), any("body:investment_committee")) {
		t.Fatalf("ruolo del PMO di progetto: %v", c)
	}
	if c := caps["area_pm"]; c == nil || c["single"] == true || !slices.Contains(list(c["appointed_by"]), any("team_lead")) {
		t.Fatalf("ruolo del PM d'area: %v", c)
	}

	// Un membro dell'organo di governo c'è; l'estraneo no.
	if _, err := d.Owner.Exec(ctx, `insert into governance_body_members (tenant_id, body_id, member_id)
		select b.tenant_id, b.id, $2 from governance_bodies b where b.tenant_id = $1 and b.kind = 'investment_committee'`, e.tenID, membro.member); err != nil {
		t.Fatal(err)
	}
	// Un team con il suo responsabile e un'applicazione: dall'impatto nascerà il work package.
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web", "lead_id": lead.member}, http.StatusCreated)
	admin.do("POST", "/api/v1/architecture/applications/import", map[string]any{"csv": "codice,nome,team,criticita\nCRM,CRM clienti,Web,alta\n"}, http.StatusOK)
	var appID string
	for _, a := range list(admin.do("GET", "/api/v1/architecture/applications", nil, http.StatusOK)["items"]) {
		appID = obj(a)["id"].(string)
	}

	// --- La richiesta in Bozza, con i quattro campi ------------------------------------------------
	unit := admin.do("POST", "/api/v1/org-units", map[string]any{"name": "Filiali", "kind": "division"}, http.StatusCreated)
	const goals = "Ridurre a due giorni il tempo di apertura di un conto"
	br := admin.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Apertura conto online", "description": "I clienti aprono il conto solo in filiale.",
		"sponsor_id": sponsor.member, "requesting_unit_id": unit["id"], "estimate_high_cents": 500_000,
		"fields": map[string]any{"obiettivi": "- " + goals, "requisiti_business": "- Identificazione a distanza", "benefici_attesi": "Meno code in filiale",
			"perimetro_vincoli": "Solo persone fisiche"}}, http.StatusCreated)
	id, key := br["id"].(string), br["key"].(string)
	if br["state"] != "Bozza" {
		t.Fatalf("stato iniziale: %v", br["state"])
	}
	move := func(u *user, ref, to string, status int) map[string]any {
		t.Helper()
		return u.do("POST", "/api/v1/elements/"+ref+"/transitions", map[string]any{"to": to}, status)
	}
	// Candidata → presa in carico (l'etichetta «Prendi in carico» resta riconosciuta).
	move(admin, id, "Candidata", http.StatusOK)
	det := admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)
	took := false
	for _, tr := range list(det["transitions"]) {
		if m := obj(tr); m["to"] == "In messa a punto" && m["label"] == "Prendi in carico" {
			took = true
		}
	}
	if !took {
		t.Fatalf("il passaggio Candidata → In messa a punto deve chiamarsi «Prendi in carico»: %v", det["transitions"])
	}
	move(admin, id, "In messa a punto", http.StatusOK)

	// Stima: un impatto stimato sull'applicazione, dentro al budget.
	im := admin.do("POST", "/api/v1/demand/requests/"+key+"/impacts", map[string]any{"application_id": appID, "change_kind": "change"}, http.StatusCreated)
	imID := im["id"].(string)
	// Nella messa a punto la richiesta non aspetta i team (le aree stimano nel progetto) e il punteggio di
	// portafoglio, facoltativo, non è tra le cose che mancano.
	if pc, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+key+"/path", nil, http.StatusOK)["todo"]); strings.Contains(string(pc), "wait_team") {
		t.Fatalf("in messa a punto la richiesta non aspetta i team: %s", pc)
	}
	if ms, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)["missing"]); strings.Contains(string(ms), `"kind":"score"`) {
		t.Fatalf("il punteggio di portafoglio è facoltativo: %s", ms)
	}
	move(admin, imID, "In analisi", http.StatusOK)
	admin.do("PATCH", "/api/v1/impacts/"+imID, map[string]any{"estimate_effort_days": 12, "estimate_cost_cents": 500_000}, http.StatusOK)
	move(admin, imID, "Stimato", http.StatusOK)

	// Alla verifica del budget serve il budget approvato; poi si apre l'approvazione.
	requireEstimateBeforeBudget(t, admin, membro, id)
	budgetApprovato(t, id)
	// Prima serve anche la stima di massima nel tempo: da quale a quale trimestre. Il rimedio apre i dati della richiesta.
	if r := move(admin, id, "Verifica del budget", http.StatusUnprocessableEntity); !strings.Contains(r["detail"].(string), "stima di massima nel tempo") {
		t.Fatalf("senza il periodo previsto la verifica del budget non si chiede: %v", r)
	}
	if trs, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["transitions"]); !strings.Contains(string(trs), `"remedy":{"kind":"estimate"}`) {
		t.Fatalf("il rimedio della stima nel tempo apre i dati della richiesta: %s", trs)
	}
	period := func(from, to string, status int) map[string]any {
		t.Helper()
		return admin.do("PATCH", "/api/v1/demand/requests/"+id, map[string]any{"period_from": from, "period_to": to}, status)
	}
	if r := period("2027-Q3", "2027-Q1", http.StatusUnprocessableEntity); r["code"] != "validation.demand.period_range" {
		t.Fatalf("la fine non può venire prima dell'inizio: %v", r)
	}
	period("2027-Q1", "2027-Q3", http.StatusNoContent)
	if d := obj(admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["demand"]); d["period_from"] != "2027-Q1" || d["period_to"] != "2027-Q3" {
		t.Fatalf("il periodo previsto si rilegge per trimestre: %v", d)
	}
	move(admin, id, "Verifica del budget", http.StatusOK)
	inbox := sponsor.do("GET", "/api/v1/approvals/inbox", nil, http.StatusOK)["items"].([]any)
	if len(inbox) != 1 {
		t.Fatalf("l'approvazione della verifica del budget è dello sponsor: %v", inbox)
	}
	sponsor.do("POST", "/api/v1/approvals/steps/"+obj(inbox[0])["step_id"].(string)+"/decision", map[string]any{"decision": "approved"}, http.StatusNoContent)
	if s := state(t, admin, key); s != "In portafoglio" {
		t.Fatalf("stato dopo l'approvazione: %s", s)
	}

	// --- Il progetto nasce da solo in «Disegno», con il BR in bozza ---------------------------------
	got := admin.do("GET", "/api/v1/demand/requests/"+key+"/project", nil, http.StatusOK)
	pr := obj(got["project"])
	if pr == nil {
		t.Fatalf("la regola d'ingresso in portafoglio non ha fatto nascere il progetto: %v", got)
	}
	pk, pid := pr["key"].(string), pr["id"].(string)
	if s := state(t, admin, pk); s != "Disegno" {
		t.Fatalf("il progetto nasce in %q", s)
	}
	// Il progetto eredita il periodo previsto della richiesta come finestra di partenza.
	if pe := obj(admin.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK)["element"]); !strings.HasPrefix(fmt.Sprint(pe["start_at"]), "2027-01-01") || !strings.HasPrefix(fmt.Sprint(pe["due_at"]), "2027-09-30") {
		t.Fatalf("il progetto parte dal periodo previsto della richiesta: %v → %v", pe["start_at"], pe["due_at"])
	}
	// La richiesta in portafoglio non si porta in esecuzione a mano: la porta avanti il progetto quando parte.
	if r := move(admin, id, "In esecuzione", http.StatusUnprocessableEntity); !strings.Contains(r["detail"].(string), "insieme al suo progetto") {
		t.Fatalf("la richiesta va in esecuzione solo col progetto: %v", r)
	}
	// Il rimedio non è un campo da compilare: porta al progetto. E «Cosa faccio adesso» dice che si aspetta lui.
	det2, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["transitions"])
	if !strings.Contains(string(det2), `"remedy":{"kind":"project"}`) {
		t.Fatalf("il cancello deve portare al progetto: %s", det2)
	}
	pc, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+key+"/path", nil, http.StatusOK)["todo"])
	if !strings.Contains(string(pc), `"kind":"wait_project"`) || !strings.Contains(string(pc), `"key":"`+pk+`"`) || strings.Contains(string(pc), "unblock") {
		t.Fatalf("la richiesta aspetta il progetto %s: %s", pk, pc)
	}
	if strings.Contains(string(pc), "wait_team") {
		t.Fatalf("le stime dei team si seguono sul progetto, non sulla richiesta: %s", pc)
	}
	// La richiesta dice che è il progetto a portarla avanti: l'interfaccia toglie le schede che stanno sul progetto.
	if led, _ := admin.do("GET", "/api/v1/elements/"+key, nil, http.StatusOK)["project_led"].(bool); !led {
		t.Fatal("la richiesta del modello deve risultare portata avanti dal progetto (project_led)")
	}
	sm := admin.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)
	if sm["requirements"] != nil {
		t.Fatalf("i requisiti stanno sul progetto, non nella sintesi della richiesta: %v", sm["requirements"])
	}
	// L'unica cosa che ferma il passaggio successivo è l'attesa del progetto: la sintesi non la elenca tra i blocchi.
	if ms, _ := json.Marshal(sm["missing"]); strings.Contains(string(ms), `"kind":"blocked"`) {
		t.Fatalf("in portafoglio la sintesi non mette l'attesa del progetto tra i blocchi: %s", ms)
	}
	// Dal disegno non si salta all'esecuzione.
	move(admin, pid, "In esecuzione", http.StatusUnprocessableEntity)
	var brItem map[string]any
	for _, it := range list(admin.do("GET", "/api/v1/projects/"+pk+"/document-plan", nil, http.StatusOK)["items"]) {
		if m := obj(it); m["row_key"] == "business_requirements" {
			brItem = m
		}
	}
	if brItem == nil || brItem["status"] != "pending" || brItem["page_key"] == "" || brItem["page_key"] == nil {
		t.Fatalf("il BR deve nascere in bozza con la sua pagina: %v", brItem)
	}
	page := admin.do("GET", "/api/v1/kb/pages/"+brItem["page_key"].(string), nil, http.StatusOK)["page"].(map[string]any)["body"].(string)
	for _, w := range []string{goals, "Identificazione a distanza", "Meno code in filiale", "Solo persone fisiche", "I clienti aprono il conto solo in filiale.",
		"## Dati personali e intelligenza artificiale", "## Criteri di accettazione"} {
		if !strings.Contains(page, w) {
			t.Errorf("il BR deve contenere %q, ha: %s", w, page)
		}
	}
	if strings.Contains(page, "{{") {
		t.Errorf("segnaposto rimasti nel BR: %s", page)
	}

	// --- Le valutazioni stanno sul progetto e sui work package, non sulla richiesta ---------------------
	if n := count(`select count(*) from ext_review where request_id::text = $1 and project_id is null and work_package_id is null`, id); n != 0 {
		t.Fatalf("sulla richiesta non si aprono valutazioni: %d", n)
	}
	for _, g := range list(reqDef["gates"]) {
		if k := obj(g)["key"]; k == "analisi_tecnica" || strings.Contains(obj(g)["condition"].(string), "valutazioni_") {
			t.Errorf("la richiesta non deve avere cancelli di valutazioni tecniche: %v", g)
		}
	}

	// --- Chi nomina chi ----------------------------------------------------------------------------
	base := "/api/v1/elements/" + pk + "/stakeholders/project_pmo"
	r := estraneo.do("PUT", base, map[string]any{"member_id": pmo.member}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.stakeholders.not_appointer" {
		t.Fatalf("un estraneo non nomina il PMO di progetto: %v", r)
	}
	// Prima della nomina il cancello d'avvio della pianificazione blocca.
	if r := move(admin, pid, "In pianificazione", http.StatusUnprocessableEntity); !strings.Contains(r["detail"].(string), "chi coordina") {
		t.Fatalf("il cancello deve chiedere chi coordina: %v", r)
	}
	membro.do("PUT", base, map[string]any{"member_id": pmo.member}, http.StatusOK)
	if n := count(`select count(*) from role_assignments sh join roles r on r.tenant_id = sh.tenant_id and r.id = sh.role_id
		where sh.element_id::text = $1 and r.key = 'project_pmo' and sh.member_id::text = $2`, pid, pmo.member); n != 1 {
		t.Fatalf("il PMO di progetto nominato dal membro dell'organo: %d", n)
	}
	// Il PM d'area lo nomina chi ha la responsabilità del team del work package, non un estraneo.
	var wpKey string
	if err := d.Owner.QueryRow(ctx, `select e.ref from ext_work_package w join elements e on e.tenant_id = w.tenant_id and e.id = w.element_id
		where w.project_id::text = $1 limit 1`, pid).Scan(&wpKey); err != nil {
		t.Fatalf("il work package nato dall'impatto: %v", err)
	}
	wpBase := "/api/v1/elements/" + wpKey + "/stakeholders/area_pm"
	r = estraneo.do("PUT", wpBase, map[string]any{"member_id": estraneo.member}, http.StatusUnprocessableEntity)
	if r["code"] != "validation.stakeholders.not_appointer" {
		t.Fatalf("un estraneo non nomina il PM d'area: %v", r)
	}
	lead.do("PUT", wpBase, map[string]any{"member_id": estraneo.member}, http.StatusOK)

	// --- La dimensione del progetto si indica prima di lasciare il disegno --------------------------
	if r := move(admin, pid, "In pianificazione", http.StatusUnprocessableEntity); !strings.Contains(r["detail"].(string), "dimensione del progetto") {
		t.Fatalf("il cancello deve chiedere la dimensione del progetto: %v", r)
	}
	if trs, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK)["transitions"]); !strings.Contains(string(trs), `"remedy":{"kind":"field","target":"project_size"}`) {
		t.Fatalf("il cancello della dimensione deve portare al campo: %s", trs)
	}
	size := func(ref string) {
		t.Helper()
		v := obj(admin.do("GET", "/api/v1/elements/"+ref, nil, http.StatusOK)["element"])
		admin.do("PATCH", "/api/v1/elements/"+v["id"].(string), map[string]any{"version": v["version"], "fields": map[string]any{"project_size": "Media"}}, http.StatusOK)
	}
	size(pk)

	// --- Il cancello d'avvio: il costo pianificato deve stare nel budget approvato ------------------
	move(admin, pid, "In pianificazione", http.StatusOK)
	// Le valutazioni previste (sicurezza, architettura, privacy) si aprono sui work package del progetto quando
	// il progetto entra in pianificazione, per le regole che il modello porta nel processo del progetto.
	onProject := `select count(*) from ext_review where project_id::text = $1
		or work_package_id in (select element_id from ext_work_package where project_id::text = $1)`
	if n := count(onProject, pid); n == 0 {
		t.Fatalf("le valutazioni previste devono aprirsi sui work package del progetto")
	}
	if n := count(`select count(*) from ext_review where request_id::text = $1 and project_id is null and work_package_id is null`, id); n != 0 {
		t.Fatalf("sulla richiesta non si aprono valutazioni: %d", n)
	}
	// Il cancello delle valutazioni non è ciò che questo giro prova: si chiudono per arrivare al cancello del costo.
	if _, err := d.Owner.Exec(ctx, `update ext_review set stage = 'cancelled' where tenant_id = $1 and (project_id::text = $2
		or work_package_id in (select element_id from ext_work_package where project_id::text = $2))`, e.tenID, pid); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Owner.Exec(ctx, `update ext_impact set estimate_cost_cents = 2000000 where tenant_id = $1 and element_id::text = $2`, e.tenID, imID); err != nil {
		t.Fatal(err)
	}
	// Dalla pianificazione non si salta all'esecuzione: prima il business recepisce stime e piano, e i controlli
	// dell'avvio stanno sul passaggio che glielo chiede.
	const waitBusiness = "In attesa del business"
	move(admin, pid, "In esecuzione", http.StatusUnprocessableEntity)
	r = move(admin, pid, waitBusiness, http.StatusUnprocessableEntity)
	if !strings.Contains(r["detail"].(string), "supera il budget approvato della richiesta") {
		t.Fatalf("il cancello deve bloccare con il suo messaggio: %v", r)
	}
	if s := state(t, admin, pk); s != "In pianificazione" {
		t.Fatalf("stato del progetto bloccato: %s", s)
	}
	if _, err := d.Owner.Exec(ctx, `update ext_impact set estimate_cost_cents = 900000 where tenant_id = $1 and element_id::text = $2`, e.tenID, imID); err != nil {
		t.Fatal(err)
	}
	// --- La parte del progetto è lo strumento di chi la segue -----------------------------------------
	// Il costo sta nel budget, ma l'area non ha ancora accettato la sua parte: il passaggio lo dice senza fermarsi.
	warned := false
	for _, tr := range list(admin.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK)["transitions"]) {
		if m := obj(tr); m["to"] == waitBusiness {
			for _, g := range list(m["gates"]) {
				if gm := obj(g); gm["key"] == "parti_accettate" && gm["ok"] != true && gm["warning"] == true {
					warned = true
				}
			}
		}
	}
	if !warned {
		t.Fatal("chi coordina deve sapere che un'area non ha ancora accettato la sua parte")
	}
	// Chi coordina coinvolge il team, il responsabile del team accetta.
	wpID := admin.do("GET", "/api/v1/elements/"+wpKey, nil, http.StatusOK)["element"].(map[string]any)["id"].(string)
	move(admin, wpID, "Proposto", http.StatusOK)
	move(lead, wpID, "Accettato", http.StatusOK)
	for _, issue := range list(obj(admin.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"])["coherence"]) {
		if obj(issue)["code"] == "wp_started_project_planning" {
			t.Fatal("accettare una parte in pianificazione non equivale ad avviarla")
		}
	}
	// La tracciabilità riunisce i requisiti dei due ambiti e l'epic nata sull'impatto.
	for _, parent := range []string{key, pk} {
		admin.do("POST", "/api/v1/elements/"+parent+"/requirements", map[string]any{"title": "Verifica " + parent, "scope": "project", "verifier_role": "demand_manager"}, http.StatusCreated)
	}
	trace := admin.do("GET", "/api/v1/projects/"+pk+"/traceability", nil, http.StatusOK)
	found := map[string]bool{}
	for _, entry := range list(trace["rows"]) {
		row := obj(entry)
		if row["type"] == "epic" {
			found["epic"] = true
		}
		if row["type"] == "requirement" && row["verification_method"] == "manual" {
			found[fmt.Sprint(row["source_key"])] = true
		}
	}
	if !found["epic"] || !found[key] || !found[pk] {
		t.Fatalf("mancano le origini o l'epic nella tracciabilità: %v", found)
	}
	// Il PM d'area (nominato sopra dal responsabile del team) pianifica dentro la sua parte, e solo lì.
	items, part := "/api/v1/projects/"+pk+"/items", "/api/v1/plan-items/"+wpKey+"/part"
	ms := estraneo.do("POST", items, map[string]any{"kind": "milestone", "parent_id": wpKey, "title": "Collaudo dell'area", "date": "2027-03-31"}, http.StatusCreated)
	estraneo.do("PATCH", "/api/v1/plan-items/"+ms["key"].(string), map[string]any{"title": "Collaudo dell'area concluso"}, http.StatusOK)
	estraneo.do("POST", items, map[string]any{"kind": "milestone", "title": "Del progetto", "date": "2027-04-30"}, http.StatusForbidden)
	estraneo.do("POST", items, map[string]any{"kind": "work_package", "title": "Un'altra parte"}, http.StatusForbidden)
	estraneo.do("PATCH", "/api/v1/plan-items/"+wpKey, map[string]any{"title": "Rinominata da chi la segue"}, http.StatusForbidden)
	membro.do("POST", items, map[string]any{"kind": "milestone", "parent_id": wpKey, "title": "Di un estraneo", "date": "2027-03-31"}, http.StatusForbidden)
	// La stima di costo la scrive chi segue la parte; la quota di budget la assegna chi coordina, dentro il budget approvato.
	estraneo.do("PUT", part, map[string]any{"estimate_cost_cents": 2000000}, http.StatusOK)
	r = move(admin, pid, waitBusiness, http.StatusUnprocessableEntity)
	if !strings.Contains(r["detail"].(string), "supera il budget approvato della richiesta") {
		t.Fatalf("il costo pianificato è la stima scritta sulla parte: %v", r)
	}
	estraneo.do("PUT", part, map[string]any{"estimate_cost_cents": 800000}, http.StatusOK)
	estraneo.do("PUT", part, map[string]any{"budget_cents": 800000}, http.StatusForbidden)
	if r = admin.do("PUT", part, map[string]any{"budget_cents": 999999999}, http.StatusUnprocessableEntity); r["code"] != "validation.projects.part_over_budget" {
		t.Fatalf("le quote non superano il budget approvato: %v", r)
	}
	// Il modello accende il budget a tranche: la quota sta dentro ciò che chi governa il budget ha sbloccato.
	if r = admin.do("PUT", part, map[string]any{"budget_cents": 850000}, http.StatusUnprocessableEntity); r["code"] != "validation.projects.part_over_unlocked" {
		t.Fatalf("senza tranche sbloccate la quota è rifiutata: %v", r)
	}
	admin.do("POST", "/api/v1/projects/"+pk+"/tranches", map[string]any{"amount_cents": 900000, "note": "Avvio dei lavori"}, http.StatusCreated)
	one := obj(list(admin.do("PUT", part, map[string]any{"budget_cents": 850000}, http.StatusOK)["parts"])[0])
	if one["budget_cents"] != float64(850000) || one["estimate_cost_cents"] != float64(800000) || one["accepted"] != true || one["milestones"] != float64(1) {
		t.Fatalf("la parte con stima, quota e milestone: %v", one)
	}
	if rs, _ := json.Marshal(one["roles"]); !strings.Contains(string(rs), `"key":"area_pm"`) || !strings.Contains(string(rs), `"holders":["`) {
		t.Fatalf("la parte dice chi la segue: %s", rs)
	}
	if all := admin.do("GET", "/api/v1/projects/"+pk+"/parts", nil, http.StatusOK); all["to_accept"] != float64(0) || all["budget_cents"] != float64(850000) || all["started"] != false {
		t.Fatalf("il quadro delle parti del progetto: %v", all)
	}
	// Con l'accettazione della parte si aprono le valutazioni del work package: non sono ciò che questo giro prova.
	if _, err := d.Owner.Exec(ctx, `update ext_review set stage = 'cancelled' where tenant_id = $1 and (project_id::text = $2
		or work_package_id in (select element_id from ext_work_package where project_id::text = $2))`, e.tenID, pid); err != nil {
		t.Fatal(err)
	}
	// --- Il business recepisce stime e piano prima che il progetto parta ------------------------------
	// Senza un referente di business il passaggio dice cosa manca e porta a Persone e ruoli.
	if r = move(admin, pid, waitBusiness, http.StatusUnprocessableEntity); !strings.Contains(r["detail"].(string), "referente di business") {
		t.Fatalf("senza referente di business il passaggio deve dirlo: %v", r)
	}
	if trs, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+pk, nil, http.StatusOK)["transitions"]); !strings.Contains(string(trs), `"remedy":{"kind":"roles"`) {
		t.Fatalf("il cancello del referente di business deve portare ai ruoli: %s", trs)
	}
	admin.do("PUT", "/api/v1/elements/"+pk+"/stakeholders/business_owner", map[string]any{"member_id": sponsor.member, "reason": "prova"}, http.StatusOK)
	move(pmo, pid, waitBusiness, http.StatusOK)
	if all := admin.do("GET", "/api/v1/projects/"+pk+"/parts", nil, http.StatusOK); all["started"] != false {
		t.Fatalf("in attesa del business il progetto non è ancora partito: %v", all)
	}
	// Chi rappresenta il business lo trova in «Da fare», con il suo passaggio; chi coordina no.
	waits := func(u *user) (out []map[string]any) {
		for _, x := range list(u.do("GET", "/api/v1/todo", nil, http.StatusOK)["projects"]) {
			if it := obj(x); it["kind"] == "project_step" && it["id"] == pid {
				out = append(out, it)
			}
		}
		return out
	}
	if w := waits(sponsor); len(w) != 1 || obj(w[0]["step"])["to"] != "In esecuzione" {
		t.Fatalf("il business deve trovare il progetto in «Da fare»: %v", w)
	}
	if w := waits(pmo); len(w) != 0 {
		t.Fatalf("l'avvio non spetta a chi coordina: %v", w)
	}
	// L'avvio spetta a chi rappresenta il business: chi coordina non lo fa al suo posto.
	move(pmo, pid, "In esecuzione", http.StatusForbidden)
	move(sponsor, pid, "In esecuzione", http.StatusOK)
	if w := waits(sponsor); len(w) != 0 {
		t.Fatalf("partito il progetto la voce se ne va: %v", w)
	}
	if all := admin.do("GET", "/api/v1/projects/"+pk+"/parts", nil, http.StatusOK); all["started"] != true {
		t.Fatalf("il quadro delle parti dice che il progetto è partito: %v", all)
	}
	if s := state(t, admin, key); s != "In esecuzione" {
		t.Fatalf("la richiesta deve seguire il progetto: %s", s)
	}
	// Anche la chiusura segue il progetto: a mano non si chiude finché il progetto è aperto, e la pagina dice che si aspetta lui.
	if r := move(admin, id, "Chiusa", http.StatusUnprocessableEntity); !strings.Contains(r["detail"].(string), "si chiude insieme al suo progetto") {
		t.Fatalf("la richiesta si chiude solo col progetto: %v", r)
	}
	if pc, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+key+"/path", nil, http.StatusOK)["todo"]); !strings.Contains(string(pc), `"kind":"wait_project"`) || strings.Contains(string(pc), `"kind":"advance"`) {
		t.Fatalf("in esecuzione la richiesta aspetta il progetto, non invita a chiuderla: %s", pc)
	}
	if ms, _ := json.Marshal(admin.do("GET", "/api/v1/elements/"+key+"/summary", nil, http.StatusOK)["missing"]); strings.Contains(string(ms), `"kind":"blocked"`) {
		t.Fatalf("in esecuzione la sintesi non mette la chiusura del progetto tra i blocchi: %s", ms)
	}
	go2 := func(ref string, to ...string) {
		t.Helper()
		for _, s := range to {
			move(admin, ref, s, http.StatusOK)
		}
	}
	// Con un altro progetto in corso, né l'annullamento di uno né la chiusura del primo muovono la richiesta.
	extraKey, extraID := extraProject(t, admin, key, "fe731f24-876a-486f-a2ec-b44c02eaaf3f", "Intervento complementare")
	if n := admin.do("GET", "/api/v1/projects/"+extraKey+"/overview", nil, http.StatusOK)["numbers"].(map[string]any); n["work_packages"] != float64(0) || n["budget"] != nil {
		t.Fatalf("il progetto aggiuntivo ha copiato interventi o budget: %v", n)
	}
	size(extraID)
	admin.do("PUT", "/api/v1/elements/"+extraKey+"/stakeholders/business_owner", map[string]any{"member_id": sponsor.member, "reason": "prova"}, http.StatusOK)
	go2(extraID, "In pianificazione", waitBusiness)
	move(sponsor, extraID, "In esecuzione", http.StatusOK)
	_, discarded := extraProject(t, admin, key, "0392f3be-93c0-4b9d-868e-c5c2f811b6c4", "Intervento poi annullato")
	admin.do("POST", "/api/v1/elements/"+discarded+"/transitions", map[string]any{"to": "Annullato", "comment": "Non serve più"}, http.StatusOK)
	if s := state(t, admin, key); s != "In esecuzione" {
		t.Fatalf("un progetto annullato fra tanti non muove la richiesta: %s", s)
	}
	go2(pid, "In chiusura", "Chiuso")
	if s := state(t, admin, key); s != "In esecuzione" {
		t.Fatalf("il progetto aggiuntivo tiene aperta la richiesta: %s", s)
	}
	if ov := jsonString(admin.do("GET", "/api/v1/projects/"+pk+"/overview", nil, http.StatusOK)["numbers"].(map[string]any)["coherence"]); strings.Contains(ov, "request_open_project_closed") {
		t.Fatalf("la richiesta aperta per un altro progetto non è un'incoerenza: %s", ov)
	}
	go2(extraID, "In chiusura", "Chiuso")
	if s := state(t, admin, key); s != "Chiusa" {
		t.Fatalf("la richiesta deve chiudersi con il progetto: %s", s)
	}

	// --- Un progetto nato senza richiesta ne ottiene una all'avvio -----------------------------------
	pj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Home lab", "template": "agile", "body_text": "Il laboratorio di casa"}, http.StatusCreated)
	hk, hid := pj["key"].(string), pj["id"].(string)
	if s := state(t, admin, hk); s != "Disegno" {
		t.Fatalf("un progetto da zero parte dal disegno: %s", s)
	}
	admin.do("PUT", "/api/v1/elements/"+hk+"/stakeholders/project_manager", map[string]any{"member_id": pmo.member, "reason": "prova"}, http.StatusOK)
	if n := count(`select count(*) from project_requests where project_id::text = $1`, hid); n != 0 {
		t.Fatalf("il progetto da zero non ha richieste: %d", n)
	}
	size(hk)
	admin.do("PUT", "/api/v1/elements/"+hk+"/stakeholders/business_owner", map[string]any{"member_id": sponsor.member, "reason": "prova"}, http.StatusOK)
	go2(hid, "In pianificazione", waitBusiness, "In esecuzione")
	var rtitle, rstate string
	if err := d.Owner.QueryRow(ctx, `select r.title, coalesce(o.name, '') from project_requests pr
		join elements r on r.tenant_id = pr.tenant_id and r.id = pr.request_id
		left join options o on o.tenant_id = r.tenant_id and o.id = r.state_id
		where pr.project_id::text = $1`, hid).Scan(&rtitle, &rstate); err != nil {
		t.Fatalf("all'avvio il progetto deve avere la sua richiesta in portafoglio: %v", err)
	}
	if rtitle != "Home lab" || rstate != "Bozza" {
		t.Fatalf("richiesta nata a ritroso: %q in %q", rtitle, rstate)
	}
}

// Il modello si applica anche dopo gli altri: il processo della richiesta alleggerito dal modello snello e il
// piano documentale del modello regolato si adattano, senza cambiare le richieste già avviate.
func TestDemandProjectModelAfterRegulated(t *testing.T) {
	e := newDpEnv(t, "dpg", regulated.ModelKey)
	admin := e.users["admin"]
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	reqDef := obj(admin.do("GET", "/api/v1/processes/demand_standard", nil, http.StatusOK)["current"])
	if got := phaseNames(reqDef); !slices.Contains(got, "Verifica del budget") || !slices.Contains(got, "In portafoglio") || slices.Contains(got, "Stima di massima") {
		t.Fatalf("fasi della richiesta dopo il regolato: %v", got)
	}
	plan := admin.do("GET", "/api/v1/projects/document-plan", nil, http.StatusOK)
	found := false
	for _, r := range plan["rows"].([]any) {
		if m := obj(r); m["key"] == "business_requirements" {
			found = true
			if m["approver_role"] != "project_pmo,project_manager" || m["template"] == "" {
				t.Fatalf("la riga dei requisiti di business dopo il regolato: %v", m)
			}
		}
	}
	if !found {
		t.Fatalf("manca la riga dei requisiti di business: %v", plan["rows"])
	}
	// Chi coordina può essere il solo PMO di progetto: nessun documento resta del project manager che non c'è.
	for _, r := range plan["rows"].([]any) {
		if m := obj(r); m["approver_role"] == "project_manager" || m["author_role"] == "project_manager" {
			t.Errorf("la riga «%v» vale solo per il project manager: %v", m["name"], m)
		}
	}
	// Le valutazioni stanno già sul progetto: il modello non ne aggiunge una per ogni applicazione.
	if s := jsonString(admin.do("GET", "/api/v1/processes/project_standard", nil, http.StatusOK)["current"]); strings.Contains(s, "dp_valuta_") || !strings.Contains(s, `"reg_size"`) {
		t.Errorf("valutazioni del processo del progetto dopo il regolato: %s", s)
	}
}

// requireEstimateBeforeBudget: finché manca il budget, chi manda avanti la richiesta legge che cosa manca per nome e che
// la stima va verificata prima; chi la verifica trova la voce fra le sue cose, e a stima confermata sparisce.
func requireEstimateBeforeBudget(t *testing.T, admin, checker *user, id string) {
	t.Helper()
	todo := func(u *user) (kinds []string, byKind map[string]map[string]any) {
		t.Helper()
		byKind = map[string]map[string]any{}
		for _, v := range asList(u.do("GET", "/api/v1/elements/"+id+"/path", nil, http.StatusOK)["todo"]) {
			m := asObj(v)
			kinds = append(kinds, m["kind"].(string))
			byKind[m["kind"].(string)] = m
		}
		return kinds, byKind
	}
	kinds, by := todo(admin)
	if len(kinds) < 2 || kinds[0] != "name_estimator" || by["name_estimator"]["role"] != "it_contact" {
		t.Fatalf("prima si indica chi verifica la stima: %v", by)
	}
	if !slices.Contains(asList(by["unblock"]["missing"]), any("Budget approvato")) {
		t.Fatalf("il passaggio fermo dice che cosa manca: %v", by["unblock"])
	}
	admin.do("PUT", "/api/v1/elements/"+id+"/stakeholders/it_contact", map[string]any{"member_id": checker.member}, http.StatusOK)
	if _, by = todo(admin); by["wait_estimate"]["who"] != "Membro" || by["name_estimator"] != nil {
		t.Fatalf("indicata la persona, si aspetta lei: %v", by)
	}
	if _, by = todo(checker); by["verify_estimate"]["mine"] != true {
		t.Fatalf("a chi verifica la stima tocca verificarla: %v", by)
	}
	checker.do("PUT", "/api/v1/demand/requests/"+id+"/estimate-check", map[string]any{"verified": true, "high_cents": 500_000}, http.StatusNoContent)
	if _, by = todo(admin); by["wait_estimate"] != nil || by["name_estimator"] != nil {
		t.Fatalf("a stima verificata la voce sparisce: %v", by)
	}
}
