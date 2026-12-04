package itest

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"regia/internal/api"
	"regia/internal/engine"
	"regia/internal/engine/approval"
	"regia/internal/modules/architecture"
	"regia/internal/modules/demand"
	"regia/internal/modules/knowledge"
	"regia/internal/modules/projects"
	"regia/internal/modules/risk"
	"regia/internal/modules/work"
	"regia/internal/platform/auth"
	"regia/internal/platform/tenant"
)

// Tornare indietro ovunque (seconda ondata di correzioni di usabilità, G3, G13, F5, F9, F14, F15):
//   - «Correggi la fase» per ogni tipo con processo, anche da una fase in corso (un progetto avviato per
//     errore torna In pianificazione), al responsabile dell'elemento e non solo a chi amministra i processi;
//   - i passaggi importanti chiedono conferma (avvio, annullamento);
//   - «Riprendi» da Sospesa/Sospeso torna alla fase da cui si era sospeso, e lo può fare lo sponsor;
//   - il demand manager ritira su domanda del richiedente; lo sprint chiuso si riapre; il documento
//     obsoleto torna bozza; l'incidente chiuso si riapre e si annulla anche in gestione;
//   - le organizzazioni con i processi di prima ricevono tutto come proposta, applicata da chi li amministra.
func TestTornareIndietro(t *testing.T) {
	d := needDB(t)
	ctx := context.Background()
	slug := strings.ReplaceAll("ind-"+time.Now().Format("150405.000"), ".", "")
	prov := []tenant.Provisioner{demand.Provision, architecture.Provision, work.Provision, projects.Provision, knowledge.Provision, risk.Provision}
	if _, err := tenant.Create(ctx, d, tenant.CreateInput{Slug: slug, Name: "Indietro", AdminEmail: "admin@" + slug + ".test",
		AdminPassword: testPassword, Provision: prov}); err != nil {
		t.Fatal(err)
	}
	for name, in := range map[string]tenant.MemberInput{
		"req": {MemberType: "requester", Roles: []string{"requester"}},
		"dm":  {Roles: []string{"editor"}, Groups: []string{"Demand management"}},
		"sp":  {Roles: []string{"editor"}},
		"pm":  {Roles: []string{"editor"}},
		"ed":  {Roles: []string{"editor"}},
		"im":  {Roles: []string{"incident_manager"}, Groups: []string{"Incident management"}},
	} {
		in.TenantSlug, in.Email, in.Name, in.Password = slug, name+"@"+slug+".test", name, testPassword
		if _, err := tenant.AddMember(ctx, d, in); err != nil {
			t.Fatal(err)
		}
	}
	eng := engine.New()
	ap := approval.Register(eng)
	dmSvc := demand.Register(eng, ap)
	arc := architecture.Register(eng)
	wk := work.Register(eng)
	kb := knowledge.Register(eng, ap)
	riskSvc := risk.Register(eng, ap)
	apiSrv := api.New(api.Options{
		DB: d, Auth: auth.NewService(d, time.Hour), Engine: eng, Approvals: ap, Demand: dmSvc, Arch: arc, Work: wk, Knowledge: kb, Risk: riskSvc,
		Log: slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn})),
		Web: os.DirFS(t.TempDir()), Version: "test", Dev: true, SessionTTL: time.Hour, FilesDir: t.TempDir(),
	})
	srv := httptest.NewServer(apiSrv.Handler())
	defer srv.Close()
	defer apiSrv.Close()
	u := func(name string) *user { return login(t, srv.URL, name+"@"+slug+".test", testPassword) }
	admin, req, dm, sp, pm, ed, im := u("admin"), u("req"), u("dm"), u("sp"), u("pm"), u("ed"), u("im")
	list := func(v any) []any { l, _ := v.([]any); return l }
	obj := func(v any) map[string]any { m, _ := v.(map[string]any); return m }
	move := func(who *user, ref, to, comment string, status int) map[string]any {
		t.Helper()
		el := obj(who.do("GET", "/api/v1/elements/"+ref, nil, http.StatusOK)["element"])
		return who.do("POST", "/api/v1/elements/"+el["id"].(string)+"/transitions", map[string]any{"to": to, "comment": comment}, status)
	}
	// passage: il passaggio con quell'etichetta che chi guarda vede (nil se non c'è).
	passage := func(who *user, ref, label string) map[string]any {
		for _, tr := range list(who.do("GET", "/api/v1/elements/"+ref, nil, http.StatusOK)["transitions"]) {
			if obj(tr)["label"] == label {
				return obj(tr)
			}
		}
		return nil
	}
	correction := func(who *user, ref string) map[string]any {
		return who.do("GET", "/api/v1/elements/"+ref+"/correct-phase", nil, http.StatusOK)
	}
	targets := func(c map[string]any) string {
		var out []string
		for _, x := range list(c["targets"]) {
			out = append(out, x.(string))
		}
		return strings.Join(out, ",")
	}
	setRole := func(ref, role string, who *user) {
		admin.do("PUT", "/api/v1/elements/"+ref+"/stakeholders/"+role, map[string]any{"reason": "prova", "member_id": who.member}, http.StatusOK)
	}
	proposals := func(who *user, ref string) []map[string]any {
		t.Helper()
		r := who.doRaw("GET", "/api/v1/elements/"+ref+"/process-proposals", nil)
		r.expect(t, http.StatusOK)
		var out []map[string]any
		if err := json.Unmarshal([]byte(r.body), &out); err != nil {
			t.Fatalf("proposte: %v %s", err, r.body)
		}
		return out
	}
	proposal := func(who *user, ref, key string) map[string]any {
		for _, p := range proposals(who, ref) {
			if p["key"] == key {
				return p
			}
		}
		return nil
	}

	// --- Progetto: conferma dei passaggi importanti, correzione del PM, «Riprendi» dalla fase giusta ----
	prj := admin.do("POST", "/api/v1/projects", map[string]any{"title": "Portale avviato per errore", "template": "mixed"}, http.StatusCreated)
	pk := prj["key"].(string)
	setRole(pk, "project_manager", pm)
	if tr := passage(admin, pk, "Avvia l'esecuzione"); tr == nil || tr["confirm"] != "start" {
		t.Fatalf("«Avvia l'esecuzione» deve chiedere conferma (start): %v", tr)
	}
	if tr := passage(admin, pk, "Annulla il progetto"); tr == nil || tr["confirm"] != "cancel" {
		t.Fatalf("l'annullamento deve chiedere conferma (cancel): %v", tr)
	}
	if tr := passage(admin, pk, "Sospendi"); tr == nil || tr["confirm"] != nil {
		t.Fatalf("sospendere non chiede conferma: %v", tr)
	}
	move(admin, pk, "In esecuzione", "", http.StatusOK)
	// Chi non è responsabile né amministra i processi non vede la correzione e non la fa.
	if c := correction(ed, pk); len(c) != 0 {
		t.Fatalf("un editor qualunque non deve vedere la correzione: %v", c)
	}
	back := map[string]any{"to": "In pianificazione", "reason": "avviato per errore: il budget non era approvato"}
	ed.do("POST", "/api/v1/elements/"+pk+"/correct-phase", back, http.StatusForbidden)
	// Il PM sì: da una fase in corso torna solo indietro, verso fasi già attraversate.
	c := correction(pm, pk)
	if c["phase"] != "In esecuzione" || c["closed"] != false || targets(c) != "In pianificazione" {
		t.Fatalf("correzione del PM: %v", c)
	}
	pm.do("POST", "/api/v1/elements/"+pk+"/correct-phase", map[string]any{"to": "In chiusura", "reason": "prova"}, http.StatusUnprocessableEntity)
	pm.do("POST", "/api/v1/elements/"+pk+"/correct-phase", back, http.StatusOK)
	if s := state(t, admin, pk); s != "In pianificazione" {
		t.Fatalf("dopo la correzione il progetto è in %q", s)
	}
	var audited bool
	if err := d.Owner.QueryRow(ctx, `select exists (select 1 from audit_log a join elements e on e.id = a.entity_id
		where a.action = 'element.correct_phase' and e.id = (select id from elements where id::text = $1)
		and a.payload->>'from' = 'In esecuzione' and a.payload->>'to' = 'In pianificazione')`, prj["id"]).Scan(&audited); err != nil || !audited {
		t.Fatalf("manca l'audit della correzione del progetto (%v)", err)
	}
	// Sospeso da In pianificazione, «Riprendi» torna In pianificazione (non In esecuzione).
	move(admin, pk, "Sospeso", "in attesa del budget", http.StatusOK)
	if tr := passage(admin, pk, "Riprendi il lavoro"); tr == nil || tr["to"] != "In pianificazione" || tr["back"] != true {
		t.Fatalf("«Riprendi» deve tornare In pianificazione: %v", tr)
	}
	move(admin, pk, "In pianificazione", "", http.StatusOK)
	move(admin, pk, "In esecuzione", "", http.StatusOK)
	move(admin, pk, "Sospeso", "pausa estiva", http.StatusOK)
	if tr := passage(admin, pk, "Riprendi il lavoro"); tr == nil || tr["to"] != "In esecuzione" {
		t.Fatalf("sospeso in esecuzione, «Riprendi» torna In esecuzione: %v", tr)
	}
	// Non si può forzare la fase di riserva al posto di quella da cui era sospeso.
	move(admin, pk, "In pianificazione", "", http.StatusUnprocessableEntity)

	// --- Richiesta: sospesa in Valutazione, la riprende lo sponsor e torna in Valutazione (G13) ----------
	br := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Nuovo portale fornitori"}, http.StatusCreated)
	rk := br["key"].(string)
	move(req, rk, "Inviata", "", http.StatusOK)
	move(dm, rk, "Triage", "", http.StatusOK)
	move(dm, rk, "Valutazione", "", http.StatusOK)
	setRole(rk, "sponsor", sp)
	// Il demand manager ritira su domanda del richiedente, con la motivazione (F14).
	if tr := passage(dm, rk, "Ritira"); tr == nil || tr["to"] != "Ritirata" || tr["comment_required"] != true {
		t.Fatalf("ritiro su richiesta del richiedente: %v", tr)
	}
	if tr := passage(req, rk, "Ritira"); tr != nil {
		t.Fatalf("il richiedente non ritira da sé dopo la presa in carico: %v", tr)
	}
	move(sp, rk, "Sospesa", "in attesa del budget dell'anno prossimo", http.StatusOK)
	if tr := passage(sp, rk, "Riprendi il lavoro"); tr == nil || tr["to"] != "Valutazione" || tr["back"] != true {
		t.Fatalf("lo sponsor riprende e torna in Valutazione: %v", tr)
	}
	// La correzione del demand manager: Sospesa è fuori percorso, si torna in una fase attraversata.
	if c := correction(dm, rk); c["closed"] != true || !strings.Contains(targets(c), "Valutazione") {
		t.Fatalf("correzione del demand manager: %v", c)
	}
	move(sp, rk, "Valutazione", "", http.StatusOK)

	// --- Proposta: un'organizzazione con il processo di prima («Riprendi» verso Triage) -----------------
	const proc = "/api/v1/processes/demand_standard"
	versions := func() int { return len(list(admin.do("GET", proc, nil, http.StatusOK)["versions"])) }
	def := obj(admin.do("GET", proc, nil, http.StatusOK)["current"])
	for _, tr := range list(def["transitions"]) {
		m := obj(tr)
		if slices.Contains(list(m["from"]), any("Sospesa")) {
			delete(m, "back")
			m["label"] = "Riprendi" // il nome di prima: le organizzazioni esistenti lo tengono
			m["roles"] = []string{"demand_manager"}
		}
	}
	admin.do("PUT", proc+"/draft", map[string]any{"definition": def, "notes": "come prima"}, http.StatusOK)
	admin.do("POST", proc+"/publish", map[string]any{"notes": "come prima"}, http.StatusOK)
	old := req.do("POST", "/api/v1/demand/requests", map[string]any{"title": "Sospesa sul processo di prima"}, http.StatusCreated)
	ok := old["key"].(string)
	move(req, ok, "Inviata", "", http.StatusOK)
	move(dm, ok, "Triage", "", http.StatusOK)
	move(dm, ok, "Valutazione", "", http.StatusOK)
	move(dm, ok, "Sospesa", "in pausa", http.StatusOK)
	if tr := passage(dm, ok, "Riprendi"); tr == nil || tr["to"] != "Triage" || tr["back"] == true {
		t.Fatalf("sul processo di prima «Riprendi» va in Triage: %v", tr)
	}
	// Il demand manager vede la proposta ma non la applica: sa a chi chiederla.
	if p := proposal(dm, ok, "riprendi_da_dove_era"); p == nil || p["can_enable"] != false || p["ready"] != false {
		t.Fatalf("proposta per il demand manager: %v", p)
	}
	dm.do("POST", "/api/v1/elements/"+ok+"/process-proposals/riprendi_da_dove_era", nil, http.StatusForbidden)
	// Le proposte che servono solo a chi configura non si mostrano agli altri.
	if p := proposal(dm, rk, "ritiro_su_richiesta"); p != nil {
		t.Fatalf("il processo in vigore ha già il ritiro su richiesta: %v", p)
	}
	n := versions()
	res := admin.do("POST", "/api/v1/elements/"+ok+"/process-proposals/riprendi_da_dove_era", nil, http.StatusOK)
	if versions() != n+1 || res["moved"].(float64) < 1 {
		t.Fatalf("la proposta pubblica una versione e sposta le richieste sospese: %v (versioni %d → %d)", res, n, versions())
	}
	if tr := passage(dm, ok, "Riprendi"); tr == nil || tr["to"] != "Valutazione" || tr["back"] != true {
		t.Fatalf("dopo la proposta il demand manager riprende in Valutazione: %v", tr)
	}
	if ps := proposals(admin, ok); len(ps) != 0 {
		t.Fatalf("applicata, la proposta non serve più: %v", ps)
	}
	if err := d.Owner.QueryRow(ctx, `select exists (select 1 from audit_log where action = 'process.proposal.apply'
		and payload->>'proposal' = 'riprendi_da_dove_era' and payload->>'element' = $1)`, ok).Scan(&audited); err != nil || !audited {
		t.Fatalf("manca l'audit della proposta (%v)", err)
	}

	// --- Sprint chiuso per errore: si riapre e tiene l'impegno dell'avvio (F5) ----------------------------
	admin.do("POST", "/api/v1/teams", map[string]any{"name": "Web"}, http.StatusCreated)
	today := time.Now().Format(time.DateOnly)
	spr := admin.do("POST", "/api/v1/work/spaces/WEB/sprints", map[string]any{"title": "Sprint 1", "start": today,
		"end": time.Now().AddDate(0, 0, 9).Format(time.DateOnly)}, http.StatusCreated)
	sk := spr["key"].(string)
	admin.do("POST", "/api/v1/work/sprints/"+sk+"/start", nil, http.StatusOK)
	admin.do("POST", "/api/v1/work/sprints/"+sk+"/close", map[string]any{"move_to": "backlog"}, http.StatusOK)
	var committedBefore float64
	if err := d.Owner.QueryRow(ctx, `select coalesce(committed, 0)::float8 from ext_sprint where element_id = $1`, spr["id"]).Scan(&committedBefore); err != nil {
		t.Fatal(err)
	}
	if tr := passage(admin, sk, "Riapri lo sprint"); tr == nil || tr["comment_required"] != true {
		t.Fatalf("lo sprint chiuso si riapre: %v", tr)
	}
	move(admin, sk, "Attivo", "chiuso per errore", http.StatusOK)
	var closedAt *time.Time
	var committed float64
	if err := d.Owner.QueryRow(ctx, `select closed_at, coalesce(committed, 0)::float8 from ext_sprint where element_id = $1`, spr["id"]).Scan(&closedAt, &committed); err != nil {
		t.Fatal(err)
	}
	if closedAt != nil || committed != committedBefore {
		t.Fatalf("sprint riaperto: chiusura %v, impegno %v (prima %v)", closedAt, committed, committedBefore)
	}

	// --- Documento obsoleto: torna bozza (F15) e il responsabile del processo lo corregge -----------------
	admin.do("POST", "/api/v1/kb/spaces", map[string]any{"key": "DOC", "name": "Documentazione"}, http.StatusCreated)
	pol := obj(admin.do("POST", "/api/v1/kb/spaces/DOC/pages", map[string]any{"title": "Policy di sicurezza", "template": "policy"}, http.StatusCreated)["page"])
	dk := pol["key"].(string)
	move(admin, dk, "Obsoleta", "", http.StatusUnprocessableEntity) // serve la motivazione
	move(admin, dk, "Obsoleta", "sostituita per errore", http.StatusOK)
	if c := correction(admin, dk); c["closed"] != true || targets(c) != "Bozza" {
		t.Fatalf("correzione del documento obsoleto: %v", c)
	}
	if tr := passage(admin, dk, "Ripristina come bozza"); tr == nil || tr["to"] != "Bozza" {
		t.Fatalf("il documento obsoleto torna bozza: %v", tr)
	}
	move(admin, dk, "Bozza", "la policy vale ancora", http.StatusOK)

	// --- Incidente: si annulla anche in gestione; l'incident manager corregge la fase ----------------------
	inc := im.do("POST", "/api/v1/incidents", map[string]any{"title": "Falso allarme sul gateway"}, http.StatusCreated)
	ik, _ := inc["key"].(string)
	if ik == "" {
		ik, _ = obj(inc["element"])["key"].(string)
	}
	move(im, ik, "Classificato", "", http.StatusOK)
	move(im, ik, "In gestione", "", http.StatusOK)
	if tr := passage(im, ik, "Annulla"); tr == nil || tr["to"] != "Annullato" || tr["confirm"] != "cancel" {
		t.Fatalf("l'incidente in gestione si annulla, con conferma: %v", tr)
	}
	if c := correction(admin, ik); targets(c) != "Rilevato,Classificato" {
		t.Fatalf("correzione dell'incidente in gestione: %v", c)
	}
	setRole(ik, "incident_lead", ed)
	if c := correction(ed, ik); targets(c) != "Rilevato,Classificato" {
		t.Fatalf("il responsabile dell'incidente corregge la fase: %v", c)
	}

	// --- Passaggi riservati a un ruolo (engine/riservati.go) -----------------------------------------------
	// Chi amministra non ha un ruolo sull'incidente: vede i passaggi tra i riservati e li forza, con la
	// motivazione. Chi non amministra e non ha il ruolo legge a chi spettano.
	reserved := func(who *user, label string) map[string]any {
		t.Helper()
		list, _ := who.do("GET", "/api/v1/elements/"+ik, nil, http.StatusOK)["reserved_transitions"].([]any)
		for _, x := range list {
			if obj(x)["label"] == label {
				return obj(x)
			}
		}
		return nil
	}
	if tr := passage(admin, ik, "Segna come risolto"); tr != nil {
		t.Fatalf("il passaggio riservato non è tra quelli propri dell'amministratore: %v", tr)
	}
	if tr := reserved(admin, "Segna come risolto"); tr == nil || tr["override"] != true || tr["comment_required"] != true ||
		!strings.Contains(fmt.Sprint(tr["roles"]), "·") {
		t.Fatalf("l'amministratore forza il passaggio riservato: %v", tr)
	}
	if tr := reserved(pm, "Segna come risolto"); tr == nil || tr["override"] == true || tr["roles"] == "" {
		t.Fatalf("chi non ha il ruolo legge a chi spetta: %v", tr)
	}
	if tr := reserved(ed, "Segna come risolto"); tr != nil {
		t.Fatalf("per chi ha il ruolo il passaggio è suo, non riservato: %v", tr)
	}
	move(pm, ik, "Risolto", "ci provo", http.StatusForbidden)
	move(admin, ik, "Risolto", "il responsabile è irraggiungibile", http.StatusOK)
	var forced bool
	if err := d.Owner.QueryRow(ctx, `select coalesce(bool_or((payload->>'override')::boolean and payload->>'reason' <> ''), false) from audit_log
		where action = 'element.transition' and entity_id = $1`, obj(admin.do("GET", "/api/v1/elements/"+ik, nil, http.StatusOK)["element"])["id"]).Scan(&forced); err != nil || !forced {
		t.Fatalf("l'audit segna la forzatura: %v (%v)", forced, err)
	}
}
